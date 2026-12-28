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

  # refresh another station from scratch (clear old station rows first)
  python3 scripts/iec_preset_refresh.py \
    --config scripts/iec_preset.local.json \
    --station 220KV --link-key 220kv-link-1 \
    --voltages 220,110,35,10 --line-counts 30,54,60,96 \
    --cleanup-station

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
from collections import Counter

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
        f"WHERE db_name='{db}' AND stable_name IS NOT NULL",
    )
    names = []
    for row in res.get("data") or []:
        if row:
            names.append(str(row[0]))
    return sorted(set(names))


def reset_tdengine_subtables(target, db, batch_size=200):
    user, password, host, port = parse_tdengine_target(target)
    before = tdengine_subtables(target, db)
    print(f"[TDengine {host}:{port}] before subtables={len(before)}")
    if not before:
        return 0, 0
    ok = 0
    failed = 0
    for start in range(0, len(before), batch_size):
        batch = before[start:start + batch_size]
        joined = ", ".join(f"{db}.{name}" for name in batch)
        try:
            tdengine_query(target, f"DROP TABLE IF EXISTS {joined}", timeout=180)
            ok += len(batch)
        except Exception as exc:  # keep dropping remaining batches
            failed += len(batch)
            print(f"[TDengine {host}:{port}] batch failed ({len(batch)}): {exc}", file=sys.stderr)
    after = tdengine_subtables(target, db)
    print(f"[TDengine {host}:{port}] drop ok={ok} failed={failed} after subtables={len(after)}")
    return ok, failed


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


def verify_relational(refresh_cursor, db_type, station, link_key):
    refresh_cursor.execute(
        "SELECT COUNT(*) FROM iec_link WHERE is_deleted=0 AND station=%s AND link_key=%s",
        (station, link_key),
    )
    print(f"[{db_type}] refreshed links count={refresh_cursor.fetchone()[0]}")
    refresh_cursor.execute(
        "SELECT COUNT(*), COUNT(DISTINCT m.point_name), "
        "SUM(CASE WHEN m.device_id='__unassigned__' THEN 1 ELSE 0 END), "
        "SUM(CASE WHEN m.business_type='__unassigned__' THEN 1 ELSE 0 END) "
        "FROM iec_device_point_mapping m "
        "JOIN iec_link l ON l.link_id=m.link_id AND l.is_deleted=0 "
        "WHERE m.is_deleted=0 AND m.station=%s AND m.link_key=%s",
        (station, link_key),
    )
    row = refresh_cursor.fetchone()
    print(f"[{db_type}] refreshed mappings total={row[0]} unique_names={row[1]} "
          f"unassigned_device={row[2] or 0} unassigned_business={row[3] or 0}")
    refresh_cursor.execute(
        "SELECT COUNT(*) FROM iec_device WHERE is_deleted=0 AND station=%s",
        (station,),
    )
    print(f"[{db_type}] refreshed devices count={refresh_cursor.fetchone()[0]}")


def apply_relational(args, sql_text):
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
                verify_relational(cur, db_label, args.station, args.link_key)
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
            verify_relational(cur, "MySQL", args.station, args.link_key)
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
                        help="业务站点标识，如 330KV / 220KV")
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

    parser.add_argument("--cleanup-station", action="store_true",
                        help="执行 SQL 前先删除目标 station 的既有设备与点位映射（用于彻底重建）")
    parser.add_argument("--sql-out", default=pick("sql_out", default=""),
                        help="可选，保存生成的 SQL 文件")
    parser.add_argument("--dry-run", action="store_true", help="只生成并校验，不执行数据库/时序库变更")
    parser.add_argument("--skip-subtables", action="store_true", help="跳过 TDengine 子表清理")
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
    if not args.skip_subtables and targets and not args.tdengine_db:
        parser.error("缺少 --tdengine-db，请通过 --config、命令行或 TDENGINE_DB 配置")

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
        if args.cleanup_station:
            station_sql = preset.sql_quote(args.station)
            encoding_line = (
                "SET client_encoding = 'UTF8';\n" if args.db_type in ("postgres", "opengauss")
                else "SET NAMES utf8mb4;\n"
            )
            sql_text = (
                encoding_line
                + f"DELETE FROM iec_device_point_mapping WHERE station = {station_sql};\n"
                + f"DELETE FROM iec_device WHERE station = {station_sql};\n"
                + sql_text
            )

        apply_relational(args, sql_text)
        print("提示：如刷新的是已运行链路，请重启 ieccaller 或调用 ClearPointMappingCache 清缓存，再清理子表重建 TAG。")

        if not args.skip_subtables:
            if targets:
                for target in targets:
                    reset_tdengine_subtables(target, args.tdengine_db, args.subtable_batch_size)
            else:
                print("TDengine targets not provided; skip subtable reset", file=sys.stderr)
        print("refresh completed successfully")
    finally:
        if tmp_sql and os.path.exists(tmp_sql):
            os.remove(tmp_sql)


if __name__ == "__main__":
    main()
