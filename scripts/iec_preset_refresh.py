#!/usr/bin/env python3
"""Refresh IEC 104 test environment preset devices / point mappings / TDengine tags.

Connection settings come from a local JSON config (gitignored), CLI arguments, or
environment variables. Never commit real IPs, passwords, or database names.

Examples:
  # copy scripts/iec_preset_config.example.json to scripts/iec_preset.local.json
  # and fill in local connection settings before running.

  # only generate SQL, no DB/TSDB writes
  python3 scripts/iec_preset_refresh.py \
    --config scripts/iec_preset.local.json \
    --station 330KV --link-key 330kv-link-1 \
    --sql-out /tmp/init_104_point.sql --dry-run

  # refresh relational mapping and reset TDengine subtables
  python3 scripts/iec_preset_refresh.py \
    --config scripts/iec_preset.local.json \
    --station 330KV --link-key 330kv-link-1

  # refresh relation mapping for the current 330KV link only
  python3 scripts/iec_preset_refresh.py \
    --config scripts/iec_preset.local.json \
    --station 330KV --link-key 330kv-link-1 \
    --cleanup-link

  # prune only stale binding-version subtables for the target link
  python3 scripts/iec_preset_refresh.py \
    --config scripts/iec_preset.local.json \
    --prune-stale-subtables

Environment fallback: IEC_PRESET_CONFIG, IEC_PRESET_LINK_HOST, DB_TYPE,
DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME (or MYSQL_* / PG*),
TDENGINE_TARGETS (comma separated) and TDENGINE_DB.
MySQL writes require `pymysql`: `pip install pymysql`.
PostgreSQL / openGauss writes require `psycopg` or `psycopg2`.
See docs/iec104/iec104-preset-init.md for parameters and verification steps.
"""
from __future__ import annotations

import argparse
import base64
import json
import os
import sys
import tempfile
import time
import urllib.request
from collections import Counter, defaultdict

try:
    import iec_preset_seed as preset
except ImportError:
    from importlib.machinery import SourceFileLoader
    preset = SourceFileLoader(
        "iec_preset_seed",
        os.path.join(os.path.dirname(os.path.abspath(__file__)), "iec_preset_seed.py"),
    ).load_module()


def parse_tdengine_target(raw):
    if "@" not in raw:
        raise ValueError(f"invalid TDengine target {raw!r}, expected user:password@host:port")
    auth, addr = raw.rsplit("@", 1)
    if ":" not in auth or ":" not in addr:
        raise ValueError(f"invalid TDengine target {raw!r}, expected user:password@host:port")
    user, password = auth.split(":", 1)
    host, port_str = addr.rsplit(":", 1)
    return user, password, host, int(port_str)


def tdengine_query(target, sql, timeout=120):
    user, password, host, port = parse_tdengine_target(target)
    url = f"http://{host}:{port}/rest/sql"
    token = base64.b64encode(f"{user}:{password}".encode("utf-8")).decode("ascii")
    req = urllib.request.Request(
        url,
        data=sql.encode("utf-8"),
        headers={"Authorization": f"Basic {token}", "Content-Type": "text/plain"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        body = resp.read().decode("utf-8")
    result = json.loads(body)
    if result.get("code") != 0:
        raise RuntimeError(f"TDengine error: {result.get('desc') or body[:300]}")
    return result


def tdengine_subtables(target, db):
    res = tdengine_query(
        target,
        f"SELECT table_name FROM information_schema.ins_tables "
        f"WHERE db_name={preset.sql_quote(db)} AND stable_name IS NOT NULL",
    )
    names = []
    for row in res.get("data") or []:
        if row:
            names.append(str(row[0]))
    return sorted(set(names))


def tdengine_subtable_tags(target, db, tags=None):
    """Return table_name -> {tag_name: tag_value} for the requested tag columns."""
    wanted = tags or ("tag_point_id", "tag_binding_hash", "tag_device_id", "tag_business_type")
    in_clause = ", ".join(preset.sql_quote(name) for name in wanted)
    res = tdengine_query(
        target,
        "SELECT table_name, tag_name, tag_value FROM information_schema.ins_tags "
        f"WHERE db_name={preset.sql_quote(db)} AND tag_name IN ({in_clause})",
        timeout=180,
    )
    out = defaultdict(dict)
    for row in res.get("data") or []:
        if not row or len(row) < 3:
            continue
        table_name, tag_name, tag_value = str(row[0]), str(row[1]), "" if row[2] is None else str(row[2])
        out[table_name][tag_name] = tag_value
    return out


def drop_tdengine_subtables(target, db, tables, batch_size=200):
    user, password, host, port = parse_tdengine_target(target)
    if not tables:
        return 0, 0
    ok = 0
    failed = 0
    for start in range(0, len(tables), batch_size):
        batch = tables[start:start + batch_size]
        joined = ", ".join(f"{db}.{name}" for name in batch)
        try:
            tdengine_query(target, f"DROP TABLE IF EXISTS {joined}", timeout=180)
            ok += len(batch)
        except Exception as exc:  # keep dropping remaining batches
            failed += len(batch)
            print(f"[TDengine {host}:{port}] batch failed ({len(batch)}): {exc}", file=sys.stderr)
    return ok, failed


def reset_tdengine_subtables(target, db, batch_size=200):
    user, password, host, port = parse_tdengine_target(target)
    before = tdengine_subtables(target, db)
    print(f"[TDengine {host}:{port}] reset all subtables: before={len(before)}")
    if not before:
        return 0, 0
    ok, failed = drop_tdengine_subtables(target, db, before, batch_size)
    after = tdengine_subtables(target, db)
    print(f"[TDengine {host}:{port}] reset all subtables: drop ok={ok} failed={failed} after={len(after)}")
    return ok, failed


def stale_subtables(target, db, expected_by_point, tags_by_table=None):
    """Find subtables whose semantic binding tags no longer match current relation mappings.

    Only subtables whose tag_point_id belongs to the target preset are considered,
    so other links/stations in the same TDengine database are left untouched.
    """
    tags_by_table = tags_by_table if tags_by_table is not None else tdengine_subtable_tags(target, db)
    stale = []
    current = 0
    foreign = 0
    for table_name, tags in tags_by_table.items():
        point_id = tags.get("tag_point_id", "")
        expected = expected_by_point.get(point_id)
        if expected is None:
            foreign += 1
            continue
        want = (expected["binding_hash"], expected["device_id"], expected["business_type"])
        got = (
            tags.get("tag_binding_hash", ""),
            tags.get("tag_device_id", ""),
            tags.get("tag_business_type", ""),
        )
        if got != want:
            stale.append(table_name)
        else:
            current += 1
    print(
        f"[TDengine] subtables tagged={len(tags_by_table)} current={current} "
        f"stale={len(stale)} foreign_or_ignored={foreign}"
    )
    return stale


def prune_stale_subtables(target, db, expected_by_point, batch_size=200):
    user, password, host, port = parse_tdengine_target(target)
    tags_by_table = tdengine_subtable_tags(target, db)
    stale = stale_subtables(target, db, expected_by_point, tags_by_table)
    if not stale:
        print(f"[TDengine {host}:{port}] no stale subtables to prune")
        return 0, 0
    sample = ", ".join(stale[:3])
    print(f"[TDengine {host}:{port}] pruning {len(stale)} stale subtables (e.g. {sample})")
    ok, failed = drop_tdengine_subtables(target, db, stale, batch_size)
    print(f"[TDengine {host}:{port}] prune stale subtables: drop ok={ok} failed={failed}")
    return ok, failed


def verify_tdengine(target, db, expected_by_point):
    user, password, host, port = parse_tdengine_target(target)
    tags_by_table = tdengine_subtable_tags(target, db)
    stale = stale_subtables(target, db, expected_by_point, tags_by_table)
    unassigned = sum(
        1 for tags in tags_by_table.values()
        if tags.get("tag_device_id") == preset.UNASSIGNED or tags.get("tag_business_type") == preset.UNASSIGNED
    )
    print(
        f"[TDengine {host}:{port}] verify subtables={len(tags_by_table)} "
        f"stale_for_target={len(stale)} tags_with_unassigned={unassigned}"
    )
    return stale


def split_sql_statements(sql_text):
    """Split simple SQL script into statements, respecting quotes and -- comments."""
    statements = []
    buf = []
    in_single = False
    in_line_comment = False
    i = 0
    length = len(sql_text)
    while i < length:
        ch = sql_text[i]
        nxt = sql_text[i + 1] if i + 1 < length else ""
        if in_line_comment:
            buf.append(ch)
            if ch == "\n":
                in_line_comment = False
            i += 1
            continue
        if in_single:
            buf.append(ch)
            if ch == "'":
                if nxt == "'":
                    buf.append(nxt)
                    i += 2
                    continue
                in_single = False
            i += 1
            continue
        if ch == "-" and nxt == "-":
            in_line_comment = True
            buf.append(ch)
            buf.append(nxt)
            i += 2
            continue
        if ch == "'":
            in_single = True
            buf.append(ch)
            i += 1
            continue
        if ch == ";":
            buf.append(ch)
            stmt = "".join(buf)
            meaningful = [
                line for line in stmt.splitlines()
                if line.strip() and not line.strip().startswith("--")
            ]
            if meaningful:
                statements.append(stmt.strip())
            buf = []
            i += 1
            continue
        buf.append(ch)
        i += 1
    tail = "".join(buf)
    meaningful = [
        line for line in tail.splitlines()
        if line.strip() and not line.strip().startswith("--")
    ]
    if meaningful:
        statements.append(tail.strip())
    return statements


def verify_relational(refresh_cursor, db_type, station, link_key, expected_by_point=None):
    refresh_cursor.execute(
        "SELECT COUNT(*) FROM iec_link WHERE is_deleted=0 AND station=%s AND link_key=%s",
        (station, link_key),
    )
    print(f"[{db_type}] refreshed links count={refresh_cursor.fetchone()[0]}")
    refresh_cursor.execute(
        "SELECT point_id, point_name, device_id, business_type, binding_hash "
        "FROM iec_device_point_mapping "
        "WHERE is_deleted=0 AND station=%s AND link_key=%s",
        (station, link_key),
    )
    rows = refresh_cursor.fetchall()
    names = set()
    unassigned_device = 0
    unassigned_business = 0
    bad_binding_hash = 0
    by_point_id = {}
    for point_id, point_name, device_id, business_type, binding_hash in rows:
        names.add(point_name)
        by_point_id[point_id] = (device_id, business_type, binding_hash)
        if device_id == preset.UNASSIGNED:
            unassigned_device += 1
        if business_type == preset.UNASSIGNED:
            unassigned_business += 1
        if binding_hash != preset.binding_hash(point_id, device_id, business_type):
            bad_binding_hash += 1
    missing_expected = []
    extra_points = []
    mismatch_expected = []
    if expected_by_point is not None:
        missing_expected = [pid for pid in expected_by_point if pid not in by_point_id]
        extra_points = [pid for pid in by_point_id if pid not in expected_by_point]
        for point_id, (device_id, business_type, binding_hash) in by_point_id.items():
            expected = expected_by_point.get(point_id)
            if not expected:
                continue
            want = (expected["device_id"], expected["business_type"], expected["binding_hash"])
            if (device_id, business_type, binding_hash) != want:
                mismatch_expected.append(point_id)
    print(f"[{db_type}] refreshed mappings total={len(rows)} "
          f"unique_names={len(names)} unassigned_device={unassigned_device} "
          f"unassigned_business={unassigned_business} bad_binding_hash={bad_binding_hash} "
          f"mismatch_expected={len(mismatch_expected)} "
          f"missing_expected={len(missing_expected)} extra={len(extra_points)}")
    if bad_binding_hash or missing_expected or mismatch_expected:
        raise RuntimeError(
            f"[{db_type}] 点位映射校验失败: bad_binding_hash={bad_binding_hash}, "
            f"mismatch_expected={len(mismatch_expected)}, "
            f"missing_expected={len(missing_expected)}, "
            f"sample_missing={missing_expected[:3]}, sample_mismatch={mismatch_expected[:3]}"
        )
    refresh_cursor.execute(
        "SELECT COUNT(*) FROM iec_device WHERE is_deleted=0 AND station=%s",
        (station,),
    )
    print(f"[{db_type}] refreshed devices count={refresh_cursor.fetchone()[0]}")


def apply_relational(args, sql_text, expected_by_point=None):
    missing = [name for name in ("db_host", "db_user", "db_name") if not getattr(args, name)]
    if args.db_password is None:
        missing.append("db_password")
    if missing:
        raise RuntimeError(
            f"缺少关系库配置({args.db_type}): "
            + ", ".join("--" + name.replace("_", "-") for name in missing)
            + "；请通过 --config、命令行或 DB_* / MYSQL_* / PG* 环境变量提供"
        )

    if args.db_type in ("postgres", "opengauss"):
        db_label = "openGauss" if args.db_type == "opengauss" else "PostgreSQL"
        try:
            import psycopg
            conn = psycopg.connect(
                host=args.db_host, port=args.db_port, user=args.db_user,
                password=args.db_password, dbname=args.db_name, autocommit=True,
            )
        except ImportError:
            try:
                import psycopg2
            except ImportError as exc:
                raise RuntimeError("缺少 PostgreSQL/openGauss 驱动，请先执行: pip install psycopg 或 psycopg2") from exc
            conn = psycopg2.connect(
                host=args.db_host, port=args.db_port, user=args.db_user,
                password=args.db_password, dbname=args.db_name,
            )
            conn.autocommit = True
        try:
            with conn.cursor() as cur:
                for statement in split_sql_statements(sql_text):
                    cur.execute(statement)
                verify_relational(cur, db_label, args.station, args.link_key, expected_by_point)
        finally:
            conn.close()
        return

    try:
        import pymysql
    except ImportError as exc:
        raise RuntimeError("缺少 pymysql，请先执行: pip install pymysql") from exc
    conn = pymysql.connect(
        host=args.db_host,
        port=args.db_port,
        user=args.db_user,
        password=args.db_password,
        database=args.db_name,
        charset="utf8mb4",
        autocommit=False,
        client_flag=pymysql.constants.CLIENT.MULTI_STATEMENTS,
    )
    try:
        with conn.cursor() as cur:
            cur.execute(sql_text)
            while cur.nextset():
                pass
        conn.commit()
        with conn.cursor() as cur:
            verify_relational(cur, "MySQL", args.station, args.link_key, expected_by_point)
    except Exception:
        conn.rollback()
        raise
    finally:
        conn.close()


def collect_tdengine_targets(cfg, cli_targets):
    if cli_targets:
        return list(cli_targets)
    raw = cfg.get("tdengine_targets")
    if raw is None:
        raw = os.getenv("TDENGINE_TARGETS", "")
    if isinstance(raw, str):
        return [item.strip() for item in raw.split(",") if item.strip()]
    if isinstance(raw, list):
        return [str(item) for item in raw if item]
    return []


def main():
    pre = argparse.ArgumentParser(add_help=False)
    pre.add_argument("--config", default=os.getenv("IEC_PRESET_CONFIG", ""))
    pre_args, _ = pre.parse_known_args()
    cfg = preset.load_config(pre_args.config)

    def pick(key, env_key=None, default=None):
        if key in cfg:
            return cfg[key]
        if env_key and env_key in os.environ:
            return os.environ[env_key]
        return default

    db_type = preset.normalize_db_type(pick("db_type", "DB_TYPE", "mysql"))
    pg_like = db_type in ("postgres", "opengauss")

    def pick_db(generic_key, mysql_key, pg_key, env_generic, env_mysql, env_pg, default=None):
        keys = [generic_key,
                pg_key if pg_like else mysql_key,
                mysql_key if pg_like else pg_key]
        for key in keys:
            if key in cfg and cfg[key] is not None:
                return cfg[key]
        envs = [env_generic,
                env_pg if pg_like else env_mysql,
                env_mysql if pg_like else env_pg]
        for env_key in envs:
            if env_key and env_key in os.environ:
                return os.environ[env_key]
        return default

    parser = argparse.ArgumentParser(
        description="刷新 IEC 104 测试环境预设点位、设备绑定和 TDengine TAG",
        epilog=(
            "示例：复制 scripts/iec_preset_config.example.json 为本地忽略配置 "
            "scripts/iec_preset.local.json，填入本地连接信息后执行 "
            "python3 scripts/iec_preset_refresh.py --config scripts/iec_preset.local.json"
        ),
    )
    parser.add_argument("--config", default=pre_args.config,
                        help="本地 JSON 配置文件（放置 IP/账号/密码/数据库等连接信息，不入库）")
    parser.add_argument("--station", default=pick("station", default="330KV"),
                        help="业务站点标识（默认 330KV）")
    parser.add_argument("--link-key", default=pick("link_key", default="330kv-link-1"),
                        help="从站链路稳定业务键")
    parser.add_argument("--link-id", default=pick("link_id", default=""),
                        help="可选，不传则由 link-key 按系统规则推导")
    parser.add_argument("--link-host", default=pick("link_host", "IEC_PRESET_LINK_HOST", ""),
                        help="从站 host（通过配置/环境变量传入，不入库）")
    parser.add_argument("--link-port", type=int, default=pick("link_port", default=12404),
                        help="从站 port（用于缺失映射补齐）")
    parser.add_argument("--coa", type=int, default=pick("coa", default=1), help="公共地址")
    parser.add_argument("--dept-code", default=pick("dept_code", default=preset.DEPT_CODE),
                        help="机构编码")
    parser.add_argument("--voltages", default=pick("voltages", default=",".join(map(str, preset.DEFAULT_VOLTAGES))),
                        help="电压等级列表，从高到低，逗号分隔（默认 330,110,35,10）")
    parser.add_argument("--line-counts", default=pick("line_counts", default=",".join(map(str, preset.DEFAULT_LINE_COUNTS))),
                        help="各电压等级出线数量，与 --voltages 对应（默认 30,54,60,96）")
    parser.add_argument("--transformers", type=int, default=pick("transformers", default=preset.DEFAULT_TRANSFORMERS),
                        help="主变数量（默认 4）")
    parser.add_argument("--capacitors", type=int, default=pick("capacitors", default=preset.DEFAULT_CAPACITORS),
                        help="电容器组数量（默认 12）")
    parser.add_argument("--reactors", type=int, default=pick("reactors", default=preset.DEFAULT_REACTORS),
                        help="电抗器数量（默认 4）")
    parser.add_argument("--station-transformers", type=int,
                        default=pick("station_transformers", default=preset.DEFAULT_STATION_TRANSFORMERS),
                        help="站用变数量（默认 4）")
    parser.add_argument("--db-type", type=preset.normalize_db_type, default=db_type,
                        help="关系库类型及 SQL 方言：mysql、postgres 或 opengauss（默认 mysql）")

    parser.add_argument("--db-host", "--mysql-host", dest="db_host",
                        default=pick_db("db_host", "mysql_host", "postgres_host",
                                        "DB_HOST", "MYSQL_HOST", "PGHOST", ""))
    parser.add_argument("--db-port", "--mysql-port", dest="db_port", type=int,
                        default=int(pick_db("db_port", "mysql_port", "postgres_port",
                                            "DB_PORT", "MYSQL_PORT", "PGPORT",
                                            3306 if db_type == "mysql" else 5432)))
    parser.add_argument("--db-user", "--mysql-user", dest="db_user",
                        default=pick_db("db_user", "mysql_user", "postgres_user",
                                        "DB_USER", "MYSQL_USER", "PGUSER", ""))
    parser.add_argument("--db-password", "--mysql-password", dest="db_password",
                        default=pick_db("db_password", "mysql_password", "postgres_password",
                                        "DB_PASSWORD", "MYSQL_PASSWORD", "PGPASSWORD", None))
    parser.add_argument("--db-name", "--mysql-db", dest="db_name",
                        default=pick_db("db_name", "mysql_db", "postgres_db",
                                        "DB_NAME", "MYSQL_DB", "PGDATABASE", ""))

    parser.add_argument("--tdengine", action="append", default=[], metavar="USER:PASS@HOST:PORT",
                        help="可重复指定，刷新 TDengine 子表；也可通过配置/ TDENGINE_TARGETS 提供")
    parser.add_argument("--tdengine-db", default=pick("tdengine_db", "TDENGINE_DB", ""),
                        help="TDengine 目标数据库名（通过配置/环境变量传入）")
    parser.add_argument("--subtable-batch-size", type=int, default=200)

    parser.add_argument("--cleanup-link", "--cleanup-station", dest="cleanup_link",
                        action="store_true",
                        help="执行 SQL 前删除目标链路+COA 的既有点位映射（不删除设备、不影响其他链路）")
    parser.add_argument("--sql-out", default=pick("sql_out", default=""),
                        help="可选，保存生成的 SQL 文件")
    parser.add_argument("--dry-run", action="store_true", help="只生成并校验，不执行数据库/时序库变更")
    td_group = parser.add_mutually_exclusive_group()
    td_group.add_argument("--prune-stale-subtables", action="store_true",
                          help="只删除目标点位在当前关系库绑定指纹下已过期的 TDengine 子表")
    td_group.add_argument("--reset-subtables", action="store_true",
                          help="删除目标 TDengine 库全部子表（危险，原行为，请谨慎使用）")
    parser.add_argument("--skip-subtables", action="store_true",
                        help="跳过全部 TDengine 子表读/写（兼容旧参数，默认即不主动删除）")
    args = parser.parse_args()

    if (not args.dry_run or args.sql_out) and not args.link_host:
        parser.error("缺少 --link-host，请通过 --config、命令行或 IEC_PRESET_LINK_HOST 配置")

    preset.STATION = args.station
    preset.DEPT_CODE = args.dept_code
    preset.configure_layout(
        voltages=args.voltages,
        line_counts=args.line_counts,
        transformers=args.transformers,
        capacitors=args.capacitors,
        reactors=args.reactors,
        station_transformers=args.station_transformers,
    )
    points, devices = preset.generate()
    bt_dist = Counter(p[3] for p in points)
    dt_dist = Counter(d[1] for d in devices.values())
    link_id = args.link_id or preset.link_id_from_key(args.link_key)
    expected_by_point = {}
    for ioa, name, device_id, business_type, point_type in points:
        point_id = f"{link_id}_{args.coa}_{ioa}"
        binding_hash = preset.binding_hash(point_id, device_id, business_type)
        if not binding_hash:
            raise RuntimeError(f"binding_hash 生成失败: point_id={point_id!r}")
        expected_by_point[point_id] = {
            "ioa": ioa,
            "point_name": name,
            "device_id": device_id,
            "business_type": business_type,
            "point_type": point_type,
            "binding_hash": binding_hash,
        }
    print(f"target station={args.station} link_key={args.link_key} link_id={link_id} "
          f"points={len(points)} devices={len(devices)} business_types={dict(bt_dist)} "
          f"device_types={dict(dt_dist)}")
    if args.dry_run:
        print("dry-run: no changes applied")
        if args.sql_out:
            preset.write_sql(
                args.sql_out, points, devices, station=args.station, dept_code=args.dept_code,
                link_key=args.link_key, link_id=link_id, host=args.link_host,
                port=args.link_port, coa=args.coa, db_type=args.db_type,
            )
            print(f"sql written: {args.sql_out}")
        return

    targets = collect_tdengine_targets(cfg, args.tdengine)
    td_mutation = args.prune_stale_subtables or args.reset_subtables
    if args.skip_subtables and td_mutation:
        parser.error("--skip-subtables 不能与 --prune-stale-subtables / --reset-subtables 同时使用")
    if td_mutation and targets and not args.tdengine_db:
        parser.error("缺少 --tdengine-db，请通过 --config、命令行或 TDENGINE_DB 配置")
    if td_mutation and not targets:
        print("TDengine targets not provided; skip subtable cleanup", file=sys.stderr)

    tmp_sql = None
    try:
        sql_path = args.sql_out
        if not sql_path:
            fd, tmp_sql = tempfile.mkstemp(prefix="init_104_point_", suffix=".sql")
            os.close(fd)
            sql_path = tmp_sql
        preset.write_sql(
            sql_path, points, devices, station=args.station, dept_code=args.dept_code,
            link_key=args.link_key, link_id=link_id, host=args.link_host,
            port=args.link_port, coa=args.coa, db_type=args.db_type,
        )
        print(f"sql generated: {sql_path}")
        with open(sql_path, "r", encoding="utf-8") as f:
            sql_text = f.read()
        if args.cleanup_link:
            link_id_sql = preset.sql_quote(link_id)
            encoding_line = (
                "SET client_encoding = 'UTF8';\n" if args.db_type in ("postgres", "opengauss")
                else "SET NAMES utf8mb4;\n"
            )
            # 仅清理目标链路+COA 的点位映射，避免误删同站其他链路/设备。
            sql_text = (
                encoding_line
                + "DELETE FROM iec_device_point_mapping "
                + f"WHERE link_id = {link_id_sql} AND coa = {args.coa};\n"
                + sql_text
            )

        apply_relational(args, sql_text, expected_by_point)
        print("提示：如刷新的是已运行链路，请重启 ieccaller 或调用 ClearPointMappingCache 清缓存。")

        if args.skip_subtables:
            print("skip-subtables: skip TDengine check/cleanup")
        elif targets and args.tdengine_db:
            for target in targets:
                if args.reset_subtables:
                    reset_tdengine_subtables(target, args.tdengine_db, args.subtable_batch_size)
                elif args.prune_stale_subtables:
                    prune_stale_subtables(target, args.tdengine_db, expected_by_point, args.subtable_batch_size)
                else:
                    print("TDengine subtable cleanup not requested; use --prune-stale-subtables or --reset-subtables to modify subtables", file=sys.stderr)
                verify_tdengine(target, args.tdengine_db, expected_by_point)
        else:
            print("TDengine targets not provided; skip TDengine operations", file=sys.stderr)
        print("refresh completed successfully")
    finally:
        if tmp_sql and os.path.exists(tmp_sql):
            os.remove(tmp_sql)


if __name__ == "__main__":
    main()
