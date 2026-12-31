#!/usr/bin/env python3
"""Generate realistic IEC 104 test-environment preset devices and point bindings.

Typical usage (copy scripts/iec_preset_config.example.json to a local ignored file):
  python3 scripts/iec_preset_seed.py \
    --config scripts/iec_preset.local.json \
    --sql-out model/sql/init_104_point_330kv.sql

Connection details (link_host, etc.) must come from --config, CLI arguments, or
environment variables; do not commit real IPs, passwords, or database names.

Layout parameters:
  --voltages              电压等级列表（从高到低），如 330,110,35,10
  --line-counts           各电压等级出线数量，与 --voltages 一一对应
  --transformers          主变数量（默认 4）
  --capacitors            电容器组数量（默认 12）
  --reactors              电抗器数量（默认 4）
  --station-transformers  站用变数量（默认 4）
  --db-type               关系库 SQL 方言：mysql、postgres 或 opengauss（默认 mysql）

Optional TSV catalog outputs in --out-dir:
  devices.tsv: device_id, device_name, device_type, dept_code
  points.tsv:  ioa, point_name, device_id, business_type, point_type

Each generated device is classified into a business device_type (一次设备 / 二次装置 /
在线监测装置 / 采集网关 / 传感器 / 辅助设备 / 其他) based on its station hierarchy
and asset role.

Point types are resolved from the test TDengine IOA allocation and the naming
templates cover production-style hierarchy: primary equipment (main transformer,
breaker), components (oil chromatograph, fan module, SF6 host, TH sensor) and
secondary devices (protection / measurement / metering).

When the configured station layout is smaller than the default test IOA pool,
the generator emits only as many points as the configured devices can bind,
instead of failing; the default 330KV layout always produces 14804 points.
See docs/iec104/iec104-preset-init.md for the full refresh workflow.
"""
from __future__ import annotations

import argparse
import collections
import datetime
import hashlib
import json
import os

STATION = "330KV"
DEPT_CODE = "dept-330kv"
DEFAULT_VOLTAGES = (330, 110, 35, 10)
DEFAULT_LINE_COUNTS = (30, 54, 60, 96)
DEFAULT_TRANSFORMERS = 4
DEFAULT_CAPACITORS = 12
DEFAULT_REACTORS = 4
DEFAULT_STATION_TRANSFORMERS = 4
DEFAULT_POINT_COUNT = 14804

# Deterministic UUID v7 (time-ordered, 32 lowercase hex, no hyphen).
UUID7_BASE_MS = int(datetime.datetime(2026, 12, 16, tzinfo=datetime.timezone.utc).timestamp() * 1000)
POINT_UUID_SEQ_BASE = 0x10000


def uuidv7(seq, key):
    """Generate a deterministic, monotonically ordered UUID v7 string (no hyphen)."""
    ms = UUID7_BASE_MS + seq // 4096
    rand_a = seq % 4096
    digest = hashlib.sha256(key.encode("utf-8")).digest()
    rand_b = int.from_bytes(digest[:8], "big") & ((1 << 62) - 1)
    value = (
        ((ms & ((1 << 48) - 1)) << 80)
        | (0x7 << 76)
        | ((rand_a & 0xFFF) << 64)
        | (0b10 << 62)
        | rand_b
    )
    return f"{value:032x}"

# ---------------------------------------------------------------------------
# Bays / primary equipment
# ---------------------------------------------------------------------------
LINE_TYPES = {"line330", "line110", "line35", "line10"}

TRANSFORMER_COUNT = DEFAULT_TRANSFORMERS
LAYOUT_IS_DEFAULT = True


def line_type_for_voltage(voltage):
    """Map voltage level to the existing asset/protection pool category."""
    if voltage >= 220:
        return "line330"
    if voltage >= 110:
        return "line110"
    if voltage >= 30:
        return "line35"
    return "line10"


def build_bays(voltages, line_counts, transformers, capacitors, reactors, station_transformers):
    """Build bay catalog from station layout parameters.

    Default 330/110/35/10 kV layout reproduces the original 330KV catalog order:
    transformers -> buses -> couplers -> feeders per voltage -> capacitor/reactor/station transformer.
    """
    bays = []
    for i in range(1, transformers + 1):
        bays.append((f"T{i}", f"#{i}主变", "transformer"))
    for v in voltages:
        # 10kV 侧按默认生产画像不生成母线设备（与原始 330KV 目录保持一致）。
        if v > 10:
            bays.append((f"B{v}A", f"{v}kV母线I段", "bus"))
            bays.append((f"B{v}B", f"{v}kV母线II段", "bus"))
    for v in voltages:
        suffix = "母联" if v >= 110 else "分段"
        bays.append((f"C{v}", f"{v}kV{suffix}", "coupler"))
    for v, count in zip(voltages, line_counts):
        ptype = line_type_for_voltage(v)
        for n in range(1, count + 1):
            bays.append((f"L{v}_{n:02d}", f"{v}kV#{n}出线", ptype))
    for n in range(1, capacitors + 1):
        bays.append((f"CAP{n:02d}", f"#{n}电容器组", "capacitor"))
    for n in range(1, reactors + 1):
        bays.append((f"REA{n:02d}", f"#{n}电抗器", "reactor"))
    for n in range(1, station_transformers + 1):
        bays.append((f"ST{n:02d}", f"#{n}站用变", "station_transformer"))
    return bays


def load_config(path):
    """Load optional JSON config; keep local config files untracked."""
    if not path:
        return {}
    with open(path, "r", encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, dict):
        raise ValueError(f"config 文件必须是 JSON 对象: {path}")
    return data


def normalize_db_type(value):
    """Normalize relational database type for SQL dialect/driver selection."""
    raw = str(value or "mysql").strip().lower()
    if raw in ("mysql", "mariadb"):
        return "mysql"
    if raw in ("postgres", "postgresql", "pgsql", "pg"):
        return "postgres"
    if raw in ("opengauss", "open_gauss", "gaussdb"):
        return "opengauss"
    raise ValueError(f"不支持的 db_type: {value!r}，仅支持 mysql / postgres / opengauss")


def parse_int_list(raw, name, allow_empty=False):
    values = [item.strip() for item in str(raw).split(",") if item.strip()]
    if not values and not allow_empty:
        raise ValueError(f"{name} 不能为空")
    try:
        numbers = [int(item) for item in values]
    except ValueError as exc:
        raise ValueError(f"{name} 必须是逗号分隔的整数: {raw!r}") from exc
    return numbers


def configure_layout(
    voltages=None,
    line_counts=None,
    transformers=DEFAULT_TRANSFORMERS,
    capacitors=DEFAULT_CAPACITORS,
    reactors=DEFAULT_REACTORS,
    station_transformers=DEFAULT_STATION_TRANSFORMERS,
):
    """Validate layout parameters and rebuild global BAYS."""
    global BAYS, TRANSFORMER_COUNT, LAYOUT_IS_DEFAULT
    if voltages is None:
        voltages = list(DEFAULT_VOLTAGES)
    elif isinstance(voltages, str):
        voltages = parse_int_list(voltages, "voltages")
    else:
        voltages = list(voltages)
    if line_counts is None:
        line_counts = list(DEFAULT_LINE_COUNTS)
    elif isinstance(line_counts, str):
        line_counts = parse_int_list(line_counts, "line-counts")
    else:
        line_counts = list(line_counts)

    if not voltages:
        raise ValueError("voltages 不能为空")
    if len(set(voltages)) != len(voltages):
        raise ValueError(f"voltages 存在重复电压等级: {voltages}")
    if any(v <= 0 or v >= 1000 for v in voltages):
        raise ValueError(f"voltages 必须为 1~999 的正整数: {voltages}")
    if len(line_counts) != len(voltages):
        raise ValueError(
            f"line-counts 数量({len(line_counts)})必须与 voltages 数量({len(voltages)})一致"
        )
    if any(count < 1 for count in line_counts):
        raise ValueError(f"line-counts 每项必须 >= 1: {line_counts}")
    if transformers < 1:
        raise ValueError("transformers 必须 >= 1")
    if transformers > 17:
        raise ValueError("transformers 最大为 17（站点级单点 IOA 分配上限）")
    if capacitors < 1:
        raise ValueError("capacitors 必须 >= 1")
    if reactors < 1:
        raise ValueError("reactors 必须 >= 1")
    if station_transformers < 1:
        raise ValueError("station-transformers 必须 >= 1")

    BAYS = build_bays(
        voltages, line_counts, transformers, capacitors, reactors, station_transformers,
    )
    TRANSFORMER_COUNT = transformers
    LAYOUT_IS_DEFAULT = (
        tuple(voltages) == tuple(DEFAULT_VOLTAGES)
        and tuple(line_counts) == tuple(DEFAULT_LINE_COUNTS)
        and transformers == DEFAULT_TRANSFORMERS
        and capacitors == DEFAULT_CAPACITORS
        and reactors == DEFAULT_REACTORS
        and station_transformers == DEFAULT_STATION_TRANSFORMERS
    )


BAYS = []
configure_layout()


def line_assets_high():
    return [
        ("断路器", ["A相电流", "B相电流", "C相电流", "零序电流", "SF6气体压力", "储能电机电流", "分闸线圈电流", "合闸线圈电流"]),
        ("电流互感器", ["A相电流", "B相电流", "C相电流", "零序电流", "负序电流"]),
        ("电压互感器", ["A相电压", "B相电压", "C相电压", "零序电压"]),
        ("线路", ["有功功率", "无功功率", "功率因数", "频率", "正序有功功率", "正序无功功率", "正向有功电量", "正向无功电量"]),
        ("避雷器", ["泄漏电流", "动作次数", "阻性电流"]),
        ("合并单元A", ["A相采样值偏差", "B相采样值偏差", "C相采样值偏差"]),
        ("合并单元B", ["A相采样值偏差", "B相采样值偏差", "C相采样值偏差"]),
        ("智能终端A", ["装置温度", "电源电压", "GOOSE报文丢失率"]),
        ("智能终端B", ["装置温度", "电源电压", "GOOSE报文丢失率"]),
        ("线路保护装置1", ["装置温度", "电源电压", "差动电流", "制动电流", "距离保护阻抗"]),
        ("线路保护装置2", ["装置温度", "电源电压", "差动电流", "制动电流", "距离保护阻抗"]),
        ("测控装置", ["装置温度", "电源电压", "采样值偏差", "通信中断次数"]),
        ("计量装置", ["A相电流", "B相电流", "C相电流", "正向有功电量", "正向无功电量"]),
        ("故障录波器", ["装置温度", "存储剩余空间", "录波启动次数"]),
    ]


def line_assets_low():
    """10kV / 35kV feeders use overcurrent/zero-sequence protection and FTU."""
    return [
        ("断路器", ["A相电流", "B相电流", "C相电流", "零序电流", "SF6气体压力", "储能电机电流", "分闸线圈电流", "合闸线圈电流"]),
        ("电流互感器", ["A相电流", "B相电流", "C相电流", "零序电流", "负序电流"]),
        ("电压互感器", ["A相电压", "B相电压", "C相电压", "零序电压"]),
        ("线路", ["有功功率", "无功功率", "功率因数", "频率", "正序有功功率", "正序无功功率", "正向有功电量", "正向无功电量"]),
        ("避雷器", ["泄漏电流", "动作次数", "阻性电流"]),
        ("线路保护测控装置", ["装置温度", "电源电压", "过流I段定值", "过流II段定值", "零序过流定值", "重合闸充电时间", "采样值偏差", "通信中断次数"]),
        ("计量装置", ["A相电流", "B相电流", "C相电流", "正向有功电量", "正向无功电量"]),
        ("馈线终端FTU", ["装置温度", "电源电压", "通信中断次数"]),
    ]


def bus_assets():
    return [
        ("母线", ["A相电压", "B相电压", "C相电压", "零序电压", "频率", "母线有功功率", "母线无功功率"]),
        ("电压互感器", ["A相电压", "B相电压", "C相电压", "零序电压"]),
        ("避雷器", ["泄漏电流", "动作次数"]),
        ("母差保护装置", ["装置温度", "电源电压", "差流", "制动电流"]),
        ("测控装置", ["装置温度", "电源电压"]),
    ]


def coupler_assets():
    return [
        ("断路器", ["A相电流", "B相电流", "C相电流", "SF6气体压力", "储能电机电流"]),
        ("电流互感器", ["A相电流", "B相电流", "C相电流", "零序电流"]),
        ("保护装置", ["装置温度", "电源电压", "差动电流"]),
        ("测控装置", ["装置温度", "电源电压"]),
    ]


def transformer_assets():
    return [
        ("本体", ["上层油温", "绕组温度", "油位", "铁芯接地电流", "夹件接地电流", "油中溶解气体含量", "环境温度"]),
        ("有载调压装置", ["调压电机电流", "调压机构温度", "调压动作次数"]),
        ("#1冷却器", ["风机电流", "油泵电流", "冷却器出口油温"]),
        ("#2冷却器", ["风机电流", "油泵电流", "冷却器出口油温"]),
        ("高压侧套管", ["A相电流", "B相电流", "C相电流", "介损值", "电容量"]),
        ("中压侧套管", ["A相电流", "B相电流", "C相电流", "介损值", "电容量"]),
        ("低压侧套管", ["A相电流", "B相电流", "C相电流", "介损值", "电容量"]),
        ("高压侧", ["有功功率", "无功功率", "A相电流", "B相电流", "C相电流", "A相电压", "B相电压", "C相电压"]),
        ("中压侧", ["有功功率", "无功功率", "A相电流", "B相电流", "C相电流", "A相电压", "B相电压", "C相电压"]),
        ("低压侧", ["有功功率", "无功功率", "A相电流", "B相电流", "C相电流", "A相电压", "B相电压", "C相电压"]),
    ]


def capacitor_assets():
    return [
        ("电容器组", ["A相电流", "B相电流", "C相电流", "无功功率", "电容器温度"]),
        ("放电线圈", ["放电电流", "放电电压"]),
        ("串联电抗器", ["电抗器温度", "电抗率"]),
        ("断路器", ["A相电流", "B相电流", "C相电流", "SF6气体压力"]),
    ]


def reactor_assets():
    return [
        ("电抗器", ["A相电流", "B相电流", "C相电流", "电抗器温度", "无功功率"]),
        ("断路器", ["A相电流", "B相电流", "C相电流"]),
        ("保护装置", ["装置温度", "电源电压"]),
    ]


def station_assets():
    return [
        ("本体", ["上层油温", "绕组温度", "油位"]),
        ("高压侧断路器", ["A相电流", "B相电流", "C相电流"]),
        ("低压侧断路器", ["A相电流", "B相电流", "C相电流"]),
        ("温控器", ["装置温度", "风机运行电流"]),
    ]


FLOAT_ASSETS = {
    "transformer": transformer_assets,
    "bus": bus_assets,
    "coupler": coupler_assets,
    "line330": line_assets_high,
    "line110": line_assets_high,
    "line35": line_assets_low,
    "line10": line_assets_low,
    "capacitor": capacitor_assets,
    "reactor": reactor_assets,
    "station_transformer": station_assets,
}

# ---------------------------------------------------------------------------
# Signal naming pools by point type
# ---------------------------------------------------------------------------
SINGLE_POOLS = {
    "transformer": [
        ("高压侧断路器", "断路器合位"), ("高压侧断路器", "断路器分位"),
        ("中压侧断路器", "断路器合位"), ("低压侧断路器", "断路器合位"),
        ("有载调压装置", "远方位置"), ("有载调压装置", "就地位置"),
        ("本体", "压力释放动作"), ("冷却器", "电源消失"),
    ],
    "bus": [
        ("母线隔离开关", "隔离开关合位"), ("接地开关", "接地开关分位"),
        ("母差保护装置", "保护动作"), ("测控装置", "检修压板投入"),
    ],
    "coupler": [
        ("母联断路器", "断路器合位"), ("母联断路器", "断路器分位"),
        ("断路器", "远方位置"), ("断路器", "就地位置"), ("断路器", "弹簧未储能"),
    ],
    "line330": [
        ("线路断路器", "断路器合位"), ("线路断路器", "断路器分位"),
        ("线路隔离开关", "隔离开关合位"), ("接地开关", "接地开关分位"),
        ("保护装置", "保护动作"), ("保护装置", "装置告警"),
        ("线路断路器", "SF6气压低告警"), ("线路断路器", "弹簧未储能"),
        ("线路断路器", "控制回路断线"), ("重合闸装置", "重合闸投入"),
    ],
    "capacitor": [
        ("电容器组断路器", "断路器合位"), ("电容器组断路器", "断路器分位"),
        ("放电线圈", "放电完成"),
    ],
    "reactor": [
        ("电抗器断路器", "断路器合位"), ("电抗器断路器", "断路器分位"),
    ],
    "station_transformer": [
        ("高压侧断路器", "断路器合位"), ("低压侧断路器", "断路器合位"),
        ("本体", "油温高告警"),
    ],
}
SINGLE_POOLS["line110"] = SINGLE_POOLS["line35"] = SINGLE_POOLS["line10"] = SINGLE_POOLS["line330"]

DOUBLE_POOLS = {
    "transformer": [
        ("高压侧断路器", "断路器位置"), ("中压侧断路器", "断路器位置"),
        ("低压侧断路器", "断路器位置"), ("高压侧隔离开关", "隔离开关位置"),
        ("中压侧隔离开关", "隔离开关位置"), ("低压侧隔离开关", "隔离开关位置"),
        ("中性点隔离开关", "隔离开关位置"),
    ],
    "bus": [
        ("母线隔离开关", "隔离开关位置"), ("接地开关", "接地开关位置"),
        ("母联隔离开关", "隔离开关位置"),
    ],
    "coupler": [("母联断路器", "断路器位置"), ("母联隔离开关", "隔离开关位置")],
    "line330": [
        ("线路断路器", "断路器位置"), ("线路隔离开关", "隔离开关位置"),
        ("母线隔离开关", "隔离开关位置"), ("接地开关", "接地开关位置"),
        ("旁路隔离开关", "隔离开关位置"),
    ],
    "capacitor": [
        ("电容器组断路器", "断路器位置"), ("电容器组隔离开关", "隔离开关位置"),
        ("放电线圈隔离开关", "隔离开关位置"),
    ],
    "reactor": [
        ("电抗器断路器", "断路器位置"), ("电抗器隔离开关", "隔离开关位置"),
        ("接地开关", "接地开关位置"),
    ],
    "station_transformer": [
        ("高压侧断路器", "断路器位置"), ("低压侧断路器", "断路器位置"),
        ("高压侧隔离开关", "隔离开关位置"),
    ],
}
DOUBLE_POOLS["line110"] = DOUBLE_POOLS["line35"] = DOUBLE_POOLS["line10"] = DOUBLE_POOLS["line330"]

NORMAL = [
    ("测控装置", "有功功率"), ("测控装置", "无功功率"),
    ("测控装置", "功率因数"), ("测控装置", "频率"),
    ("测控装置", "A相电流"), ("测控装置", "B相电流"), ("测控装置", "C相电流"),
    ("测控装置", "A相电压"), ("测控装置", "B相电压"), ("测控装置", "C相电压"),
    ("测控装置", "零序电流"), ("测控装置", "零序电压"),
]
SCALED = [
    ("测量变送器", "上层油温"), ("测量变送器", "绕组温度"),
    ("测量变送器", "油位"), ("测量变送器", "SF6气体压力"),
    ("测量变送器", "泄漏电流"), ("测量变送器", "负荷率"),
    ("测量变送器", "母线电压百分比"), ("测量变送器", "电容器温度"),
    ("测量变送器", "电抗器温度"), ("测量变送器", "环境温度"),
]
BIT32_POOLS = {
    "transformer": [
        ("保护装置", "差动保护信号字"), ("本体", "非电量保护信号字"),
        ("有载调压装置", "调压机构状态字"), ("保护装置", "压板状态字"),
    ],
    "bus": [
        ("母差保护装置", "保护动作信号字"), ("保护装置", "装置告警字"),
        ("测控装置", "开关量状态字"),
    ],
    "coupler": [("保护装置", "保护动作信号字"), ("断路器", "机构状态字")],
    "line330": [
        ("线路保护装置1", "保护动作信号字"), ("线路保护装置2", "保护动作信号字"),
        ("故障录波器", "录波启动字"), ("测控装置", "开关量状态字"),
    ],
    "line110": [
        ("线路保护装置1", "保护动作信号字"), ("线路保护装置2", "保护动作信号字"),
        ("故障录波器", "录波启动字"), ("测控装置", "开关量状态字"),
    ],
    "line35": [
        ("线路保护测控装置", "保护动作信号字"), ("线路保护测控装置", "装置告警字"),
        ("馈线终端FTU", "开关量状态字"),
    ],
    "line10": [
        ("线路保护测控装置", "保护动作信号字"), ("线路保护测控装置", "装置告警字"),
        ("馈线终端FTU", "开关量状态字"),
    ],
}

PROT_POOLS = {
    "transformer": [
        ("保护装置", "差动保护动作事件"), ("本体", "瓦斯保护动作事件"),
        ("保护装置", "过负荷告警事件"), ("本体", "压力释放动作事件"),
    ],
    "bus": [
        ("母差保护装置", "母线差动保护动作事件"), ("保护装置", "失灵保护动作事件"),
        ("保护装置", "过流保护动作事件"),
    ],
    "coupler": [
        ("保护装置", "过流保护动作事件"), ("断路器", "断路器跳闸事件"),
        ("断路器", "重合闸动作事件"),
    ],
    "line330": [
        ("线路保护装置1", "距离保护动作事件"), ("线路保护装置1", "零序保护动作事件"),
        ("线路保护装置2", "距离保护动作事件"), ("断路器", "断路器跳闸事件"),
        ("断路器", "重合闸动作事件"),
    ],
    "line110": [
        ("线路保护装置1", "距离保护动作事件"), ("线路保护装置1", "零序保护动作事件"),
        ("线路保护装置2", "距离保护动作事件"), ("断路器", "断路器跳闸事件"),
        ("断路器", "重合闸动作事件"),
    ],
    "line35": [
        ("线路保护测控装置", "过流保护动作事件"), ("线路保护测控装置", "速断保护动作事件"),
        ("线路保护测控装置", "零序保护动作事件"), ("线路保护测控装置", "重合闸动作事件"),
        ("线路保护测控装置", "过负荷告警事件"),
    ],
    "line10": [
        ("线路保护测控装置", "过流保护动作事件"), ("线路保护测控装置", "速断保护动作事件"),
        ("线路保护测控装置", "零序保护动作事件"), ("线路保护测控装置", "重合闸动作事件"),
        ("线路保护测控装置", "过负荷告警事件"),
    ],
}

PACKED = [
    ("测控装置", "成组遥信"), ("测控装置", "变位检测信号"),
    ("保护装置", "保护动作成组信号"), ("智能终端", "开关量成组信号"),
]
STEP = [
    ("有载调压装置", "分接头档位"), ("有载调压装置", "调压目标档位"),
    ("有载调压装置", "调压限值档位"), ("无功补偿装置", "抽头档位"),
    ("串联电抗器", "抽头档位"), ("电抗器", "抽头档位"), ("站用变", "分接头档位"),
]
STEP_TYPES = {"transformer", "capacitor", "reactor", "station_transformer"} | LINE_TYPES

# 点位类型编号与 iecscope.PointType 枚举保持一致。
PTYPE_TO_POINT_TYPE = {
    "single": 1,
    "double": 2,
    "scaled": 3,
    "normal": 4,
    "step": 5,
    "bit": 6,
    "float": 7,
    "integrated": 8,
    "protection": 9,
    "start": 10,
    "output": 11,
    "packed": 12,
    "unknown": 21,
}

# ---------------------------------------------------------------------------
# Production image presets (oil chromatograph / fan / SF6 / fire / TH / O2)
# ---------------------------------------------------------------------------
OIL_CHROMA_ALARMS = [
    "乙炔告警", "油桶满", "CH4报警", "C2H4报警", "C2H6报警", "CO报警",
    "CO2报警", "O2报警", "总烃报警", "载气低压告警", "载气欠压告警",
    "设备运行异常", "监测点通讯异常", "铁芯接地电流告警",
    "铁芯接地电流监测点通讯异常", "夹件接地电流告警",
    "夹件接地电流监测点通讯异常",
]
STATION_IMAGE_SINGLE = [
    ("继保室", "继保室风机控制模块5065D-1", "ST_FJ_RELAY", "继保室风机开关1"),
    ("蓄电池舱", "电池舱1风机控制模块5065D-2", "ST_FJ_BATT1", "电池舱1风机开关"),
    ("蓄电池舱", "电池舱2风机控制模块5065D-3", "ST_FJ_BATT2", "电池舱2风机开关"),
    ("主控室", "主控室风机控制模块5065D-4", "ST_FJ_CTRL", "主控室风机开关"),
    ("35kV开关室", "35kV开关室利得SF6主机1", "ST_SF6_35KV", "风机状态"),
    ("GIS室", "GIS室利得SF6主机2", "ST_SF6_GIS", "风机状态"),
    ("海湾火警", "海湾火警GST卡", "ST_FIRE_GST", "事件内容"),
]
STATION_IMAGE_FLOAT = [
    ("继保室", "继保室后门温湿度", "ST_TH_RELAY_BACK", "继保室后门温度"),
    ("继保室", "继保室前门温湿度", "ST_TH_RELAY_FRONT", "继保室前门温度"),
    ("蓄电池舱", "蓄电池舱2温湿度", "ST_TH_BATT2", "蓄电池舱温度2"),
    ("蓄电池舱", "蓄电池舱1温湿度", "ST_TH_BATT1", "蓄电池舱温度1"),
    ("35kV开关室", "35kV开关室温湿度", "ST_TH_35KV", "35kV开关室温度"),
    ("GIS室", "GIS室温湿度", "ST_TH_GIS", "GIS室温度"),
    ("主控室", "主控室温湿度", "ST_TH_CTRL", "主控室温度"),
    ("SVG室", "SVG室温湿度", "ST_TH_SVG", "SVG室温度"),
    ("继保室", "继保室后门温湿度", "ST_TH_RELAY_BACK", "继保室后门湿度"),
    ("继保室", "继保室前门温湿度", "ST_TH_RELAY_FRONT", "继保室前门湿度"),
    ("蓄电池舱", "蓄电池舱2温湿度", "ST_TH_BATT2", "蓄电池舱湿度2"),
    ("蓄电池舱", "蓄电池舱1温湿度", "ST_TH_BATT1", "蓄电池舱湿度1"),
    ("35kV开关室", "35kV开关室温湿度", "ST_TH_35KV", "35kV开关室湿度"),
    ("GIS室", "GIS室温湿度", "ST_TH_GIS", "GIS室湿度"),
    ("主控室", "主控室温湿度", "ST_TH_CTRL", "主控室湿度"),
    ("SVG室", "SVG室温湿度", "ST_TH_SVG", "SVG室湿度"),
    ("35kV开关室", "35kV开关室利得SF6主机1", "ST_SF6_35KV", "1#氧气"),
    ("35kV开关室", "35kV开关室利得SF6主机1", "ST_SF6_35KV", "2#氧气"),
    ("35kV开关室", "35kV开关室利得SF6主机1", "ST_SF6_35KV", "3#氧气"),
]

DEV_CODES = {
    "本体": "BT", "有载调压装置": "OLTC", "#1冷却器": "COOL1", "#2冷却器": "COOL2",
    "高压侧套管": "BUSH_HV", "中压侧套管": "BUSH_MV", "低压侧套管": "BUSH_LV",
    "高压侧": "SIDE_HV", "中压侧": "SIDE_MV", "低压侧": "SIDE_LV",
    "高压侧断路器": "BRK_HV", "中压侧断路器": "BRK_MV", "低压侧断路器": "BRK_LV",
    "高压侧隔离开关": "DS_HV", "中压侧隔离开关": "DS_MV", "低压侧隔离开关": "DS_LV",
    "中性点隔离开关": "DS_N", "母线": "BUS", "电压互感器": "PT", "避雷器": "ARR",
    "母差保护装置": "BUSBAR_PROT", "测控装置": "MCU", "母联断路器": "COUPLER_BRK",
    "母联隔离开关": "COUPLER_DS", "母线隔离开关": "BUS_DS", "接地开关": "ES",
    "断路器": "BRK", "电流互感器": "CT", "线路": "LINE",
    "线路保护装置1": "LP1", "线路保护装置2": "LP2", "合并单元A": "MU_A",
    "合并单元B": "MU_B", "智能终端A": "IT_A", "智能终端B": "IT_B",
    "智能终端": "IT", "故障录波器": "DFR", "计量装置": "METER",
    "电能计量装置": "METERING", "电容器组": "CAP", "放电线圈": "DISCHARGE",
    "串联电抗器": "SER_REACTOR", "电容器组断路器": "CAP_BRK",
    "电容器组隔离开关": "CAP_DS", "放电线圈隔离开关": "DISCHARGE_DS",
    "电抗器": "REACTOR", "电抗器断路器": "REACTOR_BRK",
    "电抗器隔离开关": "REACTOR_DS", "温控器": "TEMP_CTRL",
    "保护装置": "PROT", "母联隔离开关": "COUPLER_DS", "线路断路器": "LINE_BRK",
    "线路隔离开关": "LINE_DS", "旁路隔离开关": "BYPASS_DS", "重合闸装置": "RECLOSE",
    "测量变送器": "TRANSDUCER", "无功补偿装置": "REACTIVE_CTRL", "站用变": "ST_TX",
    "冷却器": "COOLER", "线路保护测控装置": "LP_MCU", "馈线终端FTU": "FTU",
}

# ---------------------------------------------------------------------------
# Device type classification (free-text business field on iec_device)
# ---------------------------------------------------------------------------
DEVICE_TYPE_PRIMARY = "一次设备"
DEVICE_TYPE_SECONDARY = "二次装置"
DEVICE_TYPE_ONLINE_MONITOR = "在线监测装置"
DEVICE_TYPE_GATEWAY = "采集网关"
DEVICE_TYPE_SENSOR = "传感器"
DEVICE_TYPE_AUXILIARY = "辅助设备"
DEVICE_TYPE_OTHER = "其他"

PRIMARY_DEVICE_NAMES = {
    "本体", "有载调压装置", "高压侧套管", "中压侧套管", "低压侧套管",
    "高压侧", "中压侧", "低压侧", "高压侧断路器", "中压侧断路器", "低压侧断路器",
    "高压侧隔离开关", "中压侧隔离开关", "低压侧隔离开关", "中性点隔离开关",
    "母线", "电压互感器", "电流互感器", "避雷器", "母联断路器", "母联隔离开关",
    "母线隔离开关", "接地开关", "断路器", "线路", "线路断路器", "线路隔离开关",
    "旁路隔离开关", "电容器组", "放电线圈", "串联电抗器", "电容器组断路器",
    "电容器组隔离开关", "放电线圈隔离开关", "电抗器", "电抗器断路器",
    "电抗器隔离开关", "站用变",
}
SECONDARY_DEVICE_NAMES = {
    "保护装置", "母差保护装置", "测控装置", "计量装置", "电能计量装置",
    "线路保护装置1", "线路保护装置2", "线路保护测控装置", "合并单元A", "合并单元B",
    "智能终端", "智能终端A", "智能终端B", "故障录波器", "重合闸装置", "馈线终端FTU",
    "测量变送器",
}
SENSOR_DEVICE_NAMES = set()
AUXILIARY_DEVICE_NAMES = {"#1冷却器", "#2冷却器", "冷却器", "温控器"}


def classify_device_type(device_name):
    """Infer device_type from the display name and station-level role."""
    # Main transformer primary equipment is named directly as "#N主变".
    if " " not in device_name and device_name.endswith("主变"):
        return DEVICE_TYPE_PRIMARY
    # Station-level environmental / monitoring / gateway devices have location-prefixed names.
    if "油色谱" in device_name:
        return DEVICE_TYPE_ONLINE_MONITOR
    if "温湿度" in device_name:
        return DEVICE_TYPE_SENSOR
    if "SF6主机" in device_name:
        return DEVICE_TYPE_GATEWAY
    if "风机控制模块" in device_name or "火警" in device_name:
        return DEVICE_TYPE_AUXILIARY
    # Bay devices are named "<bay> <asset>"; the main transformer device has no suffix.
    display = device_name.rsplit(" ", 1)[-1] if " " in device_name else device_name
    if display in PRIMARY_DEVICE_NAMES:
        return DEVICE_TYPE_PRIMARY
    if display in SECONDARY_DEVICE_NAMES:
        return DEVICE_TYPE_SECONDARY
    if display in SENSOR_DEVICE_NAMES:
        return DEVICE_TYPE_SENSOR
    if display in AUXILIARY_DEVICE_NAMES:
        return DEVICE_TYPE_AUXILIARY
    return DEVICE_TYPE_OTHER


devices = {}
points = []


def add_device(device_id, device_name, device_type=None):
    if len(device_id) > 64:
        raise ValueError(f"device_id too long: {device_id}")
    if len(device_name) > 128:
        raise ValueError(f"device_name too long: {device_name}")
    if device_type is None:
        device_type = classify_device_type(device_name)
    if not device_type or len(device_type) > 64:
        raise ValueError(f"invalid device_type: {device_type!r} for {device_id}")
    if device_id in devices and devices[device_id] != (device_name, device_type):
        raise ValueError(
            f"device_id collision: {device_id} -> {devices[device_id]!r} vs {(device_name, device_type)!r}"
        )
    devices[device_id] = (device_name, device_type)
    return device_id


def bay_device(bay_code, bay_name, dev_name):
    """Device for a bay asset; oil chromatograph and transformer components are separated."""
    if dev_name in ("保护装置", "母差保护装置", "测量变送器"):
        display_dev = dev_name
    else:
        display_dev = dev_name
    code = DEV_CODES.get(display_dev, "DEV")
    device_id = add_device(f"{STATION}_{bay_code}_{code}", f"{bay_name} {display_dev}")
    return device_id


def effective_business_type(point_type, point_name, business_type):
    """Map point category to the base business type dictionary."""
    if point_type in ("double", "step", "packed"):
        return "telesignal"
    if point_type == "bit":
        return "alarm" if "保护动作" in point_name or "装置告警" in point_name else "telesignal"
    if point_type == "single":
        alarm_words = ("告警", "报警", "异常", "压力释放", "保护动作", "装置告警")
        return "alarm" if any(w in point_name for w in alarm_words) else "telesignal"
    return business_type


def emit(point_type, ioa, bay_code, bay_name, dev_name, sig, business_type):
    """Emit one point with realistic device hierarchy binding."""
    if point_type == "single" and dev_name == "本体" and sig == "压力释放动作":
        # A transformer level main-device binding.
        device_id = add_device(f"{STATION}_{bay_code}", bay_name)
        point_name = f"{bay_name} {sig}"
    elif bay_name.endswith("主变") and dev_name == "本体":
        if sig in ("油中溶解气体含量", "上层油温", "绕组温度"):
            # Oil chromatograph component.
            device_id = add_device(f"{STATION}_{bay_code}_YSP", f"{bay_name} 华电云通61850油色谱")
            point_name = f"{bay_name} {sig}"
        else:
            # Main transformer primary equipment.
            device_id = add_device(f"{STATION}_{bay_code}", bay_name)
            point_name = f"{bay_name} {sig}"
    else:
        device_id = bay_device(bay_code, bay_name, dev_name)
        point_name = f"{bay_name} {dev_name} {sig}"
    points.append((
        ioa, point_name, device_id,
        effective_business_type(point_type, point_name, business_type),
        PTYPE_TO_POINT_TYPE[point_type],
    ))


# ---------------------------------------------------------------------------
# IOA -> point type allocation (current TDengine test dataset)
# ---------------------------------------------------------------------------
IOA_RANGES = [
    (0, 0, "output"),
    (100, 399, "single"),
    (400, 699, "double"),
    (700, 999, "step"),
    (1000, 1299, "bit"),
    (1300, 1699, "normal"),
    (1700, 1999, "scaled"),
    (2000, 2299, "float"),
    (2300, 2599, "integrated"),
    (2600, 2699, "packed"),
    (2700, 2899, "protection"),
    (2900, 2900, "start"),
    (3000, 3000, "unknown"),
    (3100, 3100, "output"),
    (5000, 5999, "float"),
    (6000, 6999, "double"),
    (10000, 19999, "float"),
]


def spread_assign(items, combos):
    by_bay = collections.OrderedDict()
    for bay, dev, sig in combos:
        by_bay.setdefault((bay[0], bay[1]), []).append((dev, sig))
    out = []
    r = 0
    while len(out) < len(items):
        added = False
        for (bay_code, bay_name), lst in by_bay.items():
            if r < len(lst):
                out.append(((bay_code, bay_name),) + lst[r])
                added = True
                if len(out) >= len(items):
                    break
        r += 1
        if not added:
            break
    # Small custom stations may have fewer asset/signal combinations than the
    # full default IOA pool; emit the combinations that exist and leave unused
    # IOAs unmapped. The default layout always has enough combos.
    return out[: len(items)]


def bay_type_combos(pools):
    out = []
    for code, name, bt in BAYS:
        for dev, sig in pools.get(bt, []):
            out.append(((code, name, bt), dev, sig))
    return out


def float_combos():
    out = []
    for code, name, bt in BAYS:
        for dev, sigs in FLOAT_ASSETS[bt]():
            for sig in sigs:
                out.append(((code, name, bt), dev, sig))
    return out


def meter_combos():
    out = []
    for code, name, bt in BAYS:
        for sig in ("正向有功电量", "正向无功电量", "反向有功电量"):
            out.append(((code, name, bt), "电能计量装置", sig))
    return out


def pool_combos(pool, allowed):
    out = []
    for code, name, bt in BAYS:
        if bt in allowed:
            for dev, sig in pool:
                out.append(((code, name, bt), dev, sig))
    return out


def emit_image_single(ioas):
    idx = 0
    # station level devices
    for location, device_name, device_code, signal in STATION_IMAGE_SINGLE:
        ioa = ioas[idx]
        idx += 1
        device_id = add_device(f"{STATION}_{device_code}", device_name)
        if signal == "风机状态":
            point_name = f"{location}风机状态"
        elif signal == "事件内容":
            point_name = f"{location}事件内容"
        else:
            point_name = signal
        points.append((ioa, point_name, device_id, effective_business_type("single", point_name, "alarm"), 1))
    # per main transformer oil chromatograph
    for n in range(1, TRANSFORMER_COUNT + 1):
        bay_code = f"T{n}"
        bay_name = f"#{n}主变"
        device_id = add_device(f"{STATION}_{bay_code}_YSP", f"{bay_name} 华电云通61850油色谱")
        for signal in OIL_CHROMA_ALARMS:
            ioa = ioas[idx]
            idx += 1
            points.append((ioa, f"{bay_name}{signal}", device_id, effective_business_type("single", f"{bay_name}{signal}", "alarm"), 1))
    return ioas[idx:]


def emit_image_float(ioas):
    idx = 0
    for location, device_name, device_code, signal in STATION_IMAGE_FLOAT:
        ioa = ioas[idx]
        idx += 1
        device_id = add_device(f"{STATION}_{device_code}", device_name)
        points.append((ioa, signal, device_id, "telemetry", 7))
    for n in range(1, TRANSFORMER_COUNT + 1):
        bay_code = f"T{n}"
        bay_name = f"#{n}主变"
        device_id = add_device(f"{STATION}_{bay_code}_YSP", f"{bay_name} 华电云通61850油色谱")
        ioa = ioas[idx]
        idx += 1
        points.append((ioa, f"{bay_name}油温", device_id, "telemetry", 7))
    return ioas[idx:]


def generate():
    devices.clear()
    points.clear()
    by_type = collections.defaultdict(list)
    for start, end, ptype in IOA_RANGES:
        for ioa in range(start, end + 1):
            by_type[ptype].append(ioa)

    # image preset points first, then generated station assets
    single_ioas = emit_image_single(sorted(by_type["single"]))
    float_ioas = emit_image_float(sorted(by_type["float"]))

    plans = [
        ("single", single_ioas, bay_type_combos(SINGLE_POOLS), "alarm"),
        ("double", sorted(by_type["double"]), bay_type_combos(DOUBLE_POOLS), "normal"),
        ("step", sorted(by_type["step"]), pool_combos(STEP, STEP_TYPES), "normal"),
        ("bit", sorted(by_type["bit"]), bay_type_combos(BIT32_POOLS), "alarm"),
        ("normal", sorted(by_type["normal"]), pool_combos(NORMAL, set(FLOAT_ASSETS)), "telemetry"),
        ("scaled", sorted(by_type["scaled"]), pool_combos(SCALED, set(FLOAT_ASSETS)), "telemetry"),
        ("float", float_ioas, float_combos(), "telemetry"),
        ("integrated", sorted(by_type["integrated"]), meter_combos(), "telemetry"),
        ("packed", sorted(by_type["packed"]), pool_combos(PACKED, set(FLOAT_ASSETS)), "normal"),
        ("protection", sorted(by_type["protection"]), bay_type_combos(PROT_POOLS), "alarm"),
    ]
    for ptype, ioas, combos, bt in plans:
        picks = spread_assign(ioas, combos)
        for ioa, ((bay_code, bay_name), dev, sig) in zip(ioas, picks):
            emit(ptype, ioa, bay_code, bay_name, dev, sig, bt)

    # special protection signal points
    first_bay = BAYS[0]
    bay_code, bay_name, _ = first_bay
    prot_dev = add_device(f"{STATION}_{bay_code}_PROT", f"{bay_name} 保护装置")
    for ioa, sig, point_type in ((0, "保护成组启动输出信号", 10), (2900, "保护成组启动事件", 10),
                                 (3000, "保护装置动作信号", 21), (3100, "保护输出电路信号", 11)):
        points.append((ioa, f"{bay_name} 保护装置 {sig}", prot_dev, "alarm", point_type))

    points.sort()
    if LAYOUT_IS_DEFAULT and len(points) != DEFAULT_POINT_COUNT:
        raise RuntimeError(f"unexpected default point count: {len(points)}")
    names = [p[1] for p in points]
    if len(set(names)) != len(names):
        dups = [k for k, v in collections.Counter(names).items() if v > 1]
        raise RuntimeError(f"duplicate point names: {dups[:5]}")
    if any(len(n) > 128 for n in names):
        raise RuntimeError("point name exceeds 128")
    return points, devices


def sql_quote(value):
    return "'" + str(value).replace("\\", "\\\\").replace("'", "''") + "'"


def link_id_from_key(link_key):
    """Same rule as common/iec104/util.LinkIDFromKey: h + base36(link_key bytes)."""
    if not link_key or len(link_key.encode("utf-8")) > 30:
        raise ValueError("link_key 长度必须为 1~30")
    if any(not (c.isascii() and (c.isalnum() or c in "_-")) for c in link_key):
        raise ValueError("link_key 仅允许 ASCII 字母、数字、下划线、连字符")
    n = int.from_bytes(link_key.encode("ascii"), "big")
    alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
    if n == 0:
        encoded = "0"
    else:
        chars = []
        while n:
            n, rem = divmod(n, 36)
            chars.append(alphabet[rem])
        encoded = "".join(reversed(chars))
    return "h" + encoded


UNASSIGNED = "__unassigned__"
BINDING_HASH_DIGITS = 50
DEVICE_ID_MAX_BYTES = 64
BUSINESS_TYPE_MAX_BYTES = 64
POINT_ID_MAX_BYTES = 64
BINDING_FIELD_SEPARATOR = "\x1f"


def _base36(value):
    alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
    if value == 0:
        return "0"
    chars = []
    while value:
        value, rem = divmod(value, 36)
        chars.append(alphabet[rem])
    return "".join(reversed(chars))


def _valid_link_id(link_id):
    if not link_id or len(link_id) < 2 or len(link_id) > 64 or link_id[0] != "h":
        return False
    if link_id[1] == "0":
        return False
    return all(c in "0123456789abcdefghijklmnopqrstuvwxyz" for c in link_id[1:])


def _canonical_decimal(value):
    if not value or not value.isdigit():
        return False
    return value == "0" or not value.startswith("0")


def valid_point_id(point_id):
    """Match common/iec104/util.ValidPointID for point_id generated by link_id/coa/ioa."""
    if not point_id or len(point_id.encode("utf-8")) > POINT_ID_MAX_BYTES:
        return False
    parts = point_id.split("_", 2)
    if len(parts) != 3:
        return False
    link_id, coa_text, ioa_text = parts
    if not _valid_link_id(link_id) or not _canonical_decimal(coa_text) or not _canonical_decimal(ioa_text):
        return False
    coa = int(coa_text)
    ioa = int(ioa_text)
    return 0 <= coa <= 65535 and 0 <= ioa <= 0xFFFFFF


def _is_unassigned(value, max_bytes):
    value = value.strip()
    return value == "" or value == UNASSIGNED or len(value.encode("utf-8")) > max_bytes


def _valid_topic_segment(value, max_bytes):
    if not value or len(value.encode("utf-8")) > max_bytes:
        return False
    for ch in value:
        code = ord(ch)
        if code == 0 or 0x01 <= code <= 0x1F or 0x7F <= code <= 0x9F:
            return False
        if 0xFDD0 <= code <= 0xFDEF or (code & 0xFFFF) in (0xFFFE, 0xFFFF):
            return False
        if ch.isspace() or ch in "/+#{}":
            return False
    return True


def normalize_binding_device_id(value):
    value = (value or "").strip()
    if _is_unassigned(value, DEVICE_ID_MAX_BYTES) or not _valid_topic_segment(value, DEVICE_ID_MAX_BYTES):
        return UNASSIGNED
    return value


def normalize_binding_business_type(value):
    value = (value or "").strip()
    if _is_unassigned(value, BUSINESS_TYPE_MAX_BYTES) or BINDING_FIELD_SEPARATOR in value:
        return UNASSIGNED
    return value


def binding_hash(point_id, device_id, business_type):
    """Match common/iec104/util.BindingHash.

    b + left-zero-padded base36(sha256(point_id \x1f device_id \x1f business_type)),
    fixed 51 characters (prefix + 50 digits). Returns empty string for invalid point_id.
    """
    point_id = (point_id or "").strip()
    if not valid_point_id(point_id):
        return ""
    device_id = normalize_binding_device_id(device_id)
    business_type = normalize_binding_business_type(business_type)
    raw = point_id + BINDING_FIELD_SEPARATOR + device_id + BINDING_FIELD_SEPARATOR + business_type
    encoded = _base36(int.from_bytes(hashlib.sha256(raw.encode("utf-8")).digest(), "big"))
    encoded = encoded.rjust(BINDING_HASH_DIGITS, "0")
    return "b" + encoded[:BINDING_HASH_DIGITS]


def write_sql(path, points, devices, station=STATION, dept_code=DEPT_CODE,
              link_key="330kv-link-1", link_id=None, host="",
              port=12404, coa=1, db_type="mysql"):
    """Write a self-contained, idempotent refresh SQL for the target station link."""
    db_type = normalize_db_type(db_type)
    if not station or not station.strip():
        raise ValueError("station 不能为空")
    if not dept_code or not dept_code.strip():
        raise ValueError("dept_code 不能为空")
    if not host:
        raise ValueError("缺少从站 host，请通过 --link-host、IEC_PRESET_LINK_HOST 或 --config 配置")
    if not 1 <= int(coa) <= 65535:
        raise ValueError(f"coa 超出 IEC 104 公共地址范围 1~65535: {coa}")
    if not 1 <= int(port) <= 65535:
        raise ValueError(f"link_port 超出范围 1~65535: {port}")
    if not link_id:
        link_id = link_id_from_key(link_key)
    if not _valid_link_id(link_id):
        raise ValueError(f"link_id 不合法: {link_id!r}")
    is_pg = db_type in ("postgres", "opengauss")
    is_opengauss = db_type == "opengauss"
    lines = [
        "-- IEC 104 测试环境预设点位与设备初始化脚本（MySQL / PostgreSQL / openGauss）。",
        f"-- SQL 方言：{db_type}。",
        f"-- 目标链路：station={station}, link_key={link_key}, link_id={link_id}, host={host}, port={port}, coa={coa}。",
        "-- 由 scripts/iec_preset_seed.py 生成；可重复执行刷新测试环境。",
        "-- 参数说明与刷新流程见 docs/iec104/iec104-preset-init.md。",
        "-- 点位类型按当前 TDengine IOA 分布生成：单点/双点/步位置/位串/归一化/标度化/浮点/累计量/保护事件等。",
        "",
    ]
    if is_pg:
        lines += ["SET client_encoding = 'UTF8';", ""]
    else:
        lines += ["SET NAMES utf8mb4;", ""]
    lines += [
        "-- 0. 基础业务类型字典（监视方向 ASDU 业务类型，控制类点表由用户侧维护）。",
        "INSERT INTO iec_business_type (id, code, name, sort, enabled) VALUES",
        "  ('01a24f9b94b2762aa4ce5fefe3096fcc', '__unassigned__', '未分配', 0, 1),",
        "  ('01a27d80a1b27c4e9f5d3e6a7b8c9d0e', 'telesignal', '遥信', 5, 1),",
        "  ('01a24f9b95c77989ba9817e6d300ef6e', 'telemetry', '遥测', 10, 1),",
        "  ('01a24f9b963b75bc89efa4c3ece92d31', 'alarm', '告警', 20, 1),",
        "  ('01a24f9b9cca7e099fdb4aaa02859a69', 'normal', '普通', 40, 1)",
    ]
    if is_opengauss:
        lines.append(
            "ON DUPLICATE KEY UPDATE name = EXCLUDED.name, "
            "sort = EXCLUDED.sort, enabled = EXCLUDED.enabled;"
        )
    elif is_pg:
        lines.append(
            "ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, "
            "sort = EXCLUDED.sort, enabled = EXCLUDED.enabled;"
        )
    else:
        lines.append(
            "ON DUPLICATE KEY UPDATE name = VALUES(name), sort = VALUES(sort), enabled = VALUES(enabled);"
        )
    lines += [
        "",
        "-- 1. 装置（链路）元数据：host/port 统一维护在 iec_link。",
        "INSERT INTO iec_link",
        "  (id, create_time, update_time, is_deleted, create_user, update_user, station, link_key, link_id, host, port)",
        "VALUES",
        f"  ({sql_quote(uuidv7(0x20000, 'link:' + link_key))}, NOW(), NOW(), 0, 'init104', 'init104', "
        f"{sql_quote(station)}, {sql_quote(link_key)}, {sql_quote(link_id)}, {sql_quote(host)}, {port})",
    ]
    if is_opengauss:
        # openGauss 不允许 ON DUPLICATE KEY UPDATE 更新主键/唯一键字段，
        # link_key / link_id 为唯一键，仅更新非唯一业务字段。
        lines += [
            "ON DUPLICATE KEY UPDATE",
            "  station = EXCLUDED.station,",
            "  host = EXCLUDED.host,",
            "  port = EXCLUDED.port,",
        ]
    elif is_pg:
        lines += [
            "ON CONFLICT (link_key) DO UPDATE SET",
            "  station = EXCLUDED.station,",
            "  link_id = EXCLUDED.link_id,",
            "  host = EXCLUDED.host,",
            "  port = EXCLUDED.port,",
        ]
    else:
        lines += [
            "ON DUPLICATE KEY UPDATE",
            "  station = VALUES(station),",
            "  link_key = VALUES(link_key),",
            "  link_id = VALUES(link_id),",
            "  host = VALUES(host),",
            "  port = VALUES(port),",
        ]
    lines += [
        "  is_deleted = 0,",
        "  delete_time = NULL,",
        "  update_time = NOW(),",
        "  update_user = 'init104';",
        "",
        "-- 2. 设备实体：覆盖主设备、部件、测控/保护/计量等不同层级，并写入设备类型。",
        "INSERT INTO iec_device",
        "  (id, create_time, update_time, is_deleted, create_user, update_user, dept_code, station, device_id, device_name, device_type)",
        "VALUES",
    ]
    device_items = sorted(devices.items())
    batch = []
    for device_seq, (device_id, (name, device_type)) in enumerate(device_items):
        row_id = uuidv7(device_seq, "device:" + device_id)
        batch.append(
            f"  ({sql_quote(row_id)}, NOW(), NOW(), 0, 'init104', 'init104', "
            f"{sql_quote(dept_code)}, {sql_quote(station)}, {sql_quote(device_id)}, "
            f"{sql_quote(name)}, {sql_quote(device_type)})"
        )
        if len(batch) >= 400:
            lines.append(",\n".join(batch) + ",")
            batch = []
    if batch:
        lines.append(",\n".join(batch) + ",")
    lines[-1] = lines[-1].rstrip(",")
    if is_opengauss:
        # openGauss 不允许 ON DUPLICATE KEY UPDATE 更新主键/唯一键字段。
        lines.append("ON DUPLICATE KEY UPDATE")
        lines.append("  device_name = EXCLUDED.device_name,")
        lines.append("  device_type = EXCLUDED.device_type,")
        lines.append("  dept_code = EXCLUDED.dept_code,")
    elif is_pg:
        lines.append("ON CONFLICT (station, device_id) DO UPDATE SET")
        lines.append("  id = EXCLUDED.id,")
        lines.append("  device_name = EXCLUDED.device_name,")
        lines.append("  device_type = EXCLUDED.device_type,")
        lines.append("  dept_code = EXCLUDED.dept_code,")
    else:
        lines.append("ON DUPLICATE KEY UPDATE")
        lines.append("  id = VALUES(id),")
        lines.append("  device_name = VALUES(device_name),")
        lines.append("  device_type = VALUES(device_type),")
        lines.append("  dept_code = VALUES(dept_code),")
    lines.append("  is_deleted = 0,")
    lines.append("  delete_time = NULL,")
    lines.append("  update_time = NOW(),")
    lines.append("  update_user = 'init104';")
    lines.append("")

    if is_pg:
        drop_temp_sql = ["DROP TABLE IF EXISTS tmp_104_point_init;"]
        temp_suffix = ");"
    else:
        drop_temp_sql = ["DROP TEMPORARY TABLE IF EXISTS tmp_104_point_init;"]
        temp_suffix = ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;"
    lines += [
        "-- 3. 临时表承载点位预设数据，避免逐条 UPDATE。",
        *drop_temp_sql,
        "CREATE TEMPORARY TABLE tmp_104_point_init (",
        "  id VARCHAR(64) NOT NULL PRIMARY KEY,",
        "  point_id VARCHAR(80) NOT NULL,",
        "  binding_hash VARCHAR(64) NOT NULL,",
        "  ioa INT NOT NULL,",
        "  point_name VARCHAR(128) NOT NULL,",
        "  device_id VARCHAR(64) NOT NULL,",
        "  business_type VARCHAR(64) NOT NULL,",
        "  point_type INT NOT NULL DEFAULT 0,",
        "  UNIQUE (ioa)",
        temp_suffix,
        "",
        "INSERT INTO tmp_104_point_init (id, point_id, binding_hash, ioa, point_name, device_id, business_type, point_type) VALUES",
    ]
    point_batch = []
    seen_point_ids = set()
    seen_binding_hashes = set()
    for point_seq, (ioa, name, device_id, bt, point_type) in enumerate(points):
        point_row_id = uuidv7(POINT_UUID_SEQ_BASE + point_seq, f"point:{link_id}:{ioa}")
        point_id = f"{link_id}_{coa}_{ioa}"
        binding = binding_hash(point_id, device_id, bt)
        if not valid_point_id(point_id):
            raise ValueError(f"point_id 不合法: {point_id!r}")
        if len(binding) != 1 + BINDING_HASH_DIGITS:
            raise ValueError(f"binding_hash 生成失败: point_id={point_id!r} device_id={device_id!r} business_type={bt!r}")
        if point_id in seen_point_ids:
            raise ValueError(f"point_id 重复: {point_id}")
        if binding in seen_binding_hashes:
            raise ValueError(f"binding_hash 重复: {binding}")
        seen_point_ids.add(point_id)
        seen_binding_hashes.add(binding)
        point_batch.append(
            f"  ({sql_quote(point_row_id)}, {sql_quote(point_id)}, {sql_quote(binding)}, {ioa}, "
            f"{sql_quote(name)}, {sql_quote(device_id)}, {sql_quote(bt)}, {point_type})"
        )
        if len(point_batch) >= 400:
            lines.append(",\n".join(point_batch) + ",")
            point_batch = []
    if point_batch:
        lines.append(",\n".join(point_batch))
    else:
        lines[-1] = lines[-1].rstrip(",")
    lines[-1] += ";"
    lines.append("")

    lines += [
        "-- 4. 更新当前链路已有点位映射；按 (link_id, coa, ioa) 定位，包含软删除行复活。",
        "--    binding_hash 必须与 device_id/business_type 同步重算，否则触发新唯一键并导致 TAG 归属错位。",
    ]
    if is_pg:
        lines += [
            "BEGIN;",
            "UPDATE iec_device_point_mapping AS m",
            "SET point_id = t.point_id,",
            "    binding_hash = t.binding_hash,",
            "    point_name = t.point_name,",
            "    device_id = t.device_id,",
            "    business_type = t.business_type,",
            "    point_type = t.point_type,",
            "    station = " + sql_quote(station) + ",",
            "    link_key = " + sql_quote(link_key) + ",",
            "    dept_code = " + sql_quote(dept_code) + ",",
            "    is_deleted = 0,",
            "    delete_time = NULL,",
            "    update_time = NOW(),",
            "    update_user = 'init104'",
            "FROM tmp_104_point_init AS t",
            "WHERE t.ioa = m.ioa",
            f"  AND m.link_id = {sql_quote(link_id)}",
            f"  AND m.coa = {coa};",
            "COMMIT;",
        ]
    else:
        lines += [
            "START TRANSACTION;",
            "UPDATE iec_device_point_mapping m",
            "JOIN tmp_104_point_init t ON t.ioa = m.ioa",
            "SET m.point_id = t.point_id,",
            "    m.binding_hash = t.binding_hash,",
            "    m.point_name = t.point_name,",
            "    m.device_id = t.device_id,",
            "    m.business_type = t.business_type,",
            "    m.point_type = t.point_type,",
            "    m.station = " + sql_quote(station) + ",",
            "    m.link_key = " + sql_quote(link_key) + ",",
            "    m.dept_code = " + sql_quote(dept_code) + ",",
            "    m.is_deleted = 0,",
            "    m.delete_time = NULL,",
            "    m.update_time = NOW(),",
            "    m.update_user = 'init104'",
            f"WHERE m.link_id = {sql_quote(link_id)}",
            f"  AND m.coa = {coa};",
            "COMMIT;",
        ]
    lines += [
        "",
        "-- 5. 补齐缺失点位映射（已存在的行已在步骤 4 更新，这里只插入确实不存在的地址）。",
        "INSERT INTO iec_device_point_mapping",
        "  (id, create_time, update_time, is_deleted, create_user, update_user, dept_code,",
        "   station, link_key, link_id, point_id, binding_hash, coa, ioa, device_id, business_type, point_type, point_name, enable_push)",
        "SELECT t.id, NOW(), NOW(), 0, 'init104', 'init104', " + sql_quote(dept_code) + ",",
        f"       {sql_quote(station)}, {sql_quote(link_key)}, {sql_quote(link_id)},",
        f"       t.point_id, t.binding_hash, {coa}, t.ioa, t.device_id, t.business_type, t.point_type, t.point_name, 1",
        "FROM tmp_104_point_init t",
        "LEFT JOIN iec_device_point_mapping m",
        f"  ON m.link_id = {sql_quote(link_id)} AND m.coa = {coa} AND m.ioa = t.ioa",
        "WHERE m.id IS NULL;",
    ]
    lines += [
        "",
        "-- 6. 清理临时表。",
        *drop_temp_sql,
        "",
        "-- 核对参考：",
        "-- SELECT l.station, l.link_key, l.link_id, l.host, l.port, COUNT(m.id) AS points,",
        "--        COUNT(DISTINCT m.point_name) AS names,",
        "--        COUNT(DISTINCT m.binding_hash) AS hashes",
        "--   FROM iec_link l",
        "--   LEFT JOIN iec_device_point_mapping m",
        "--     ON m.link_id = l.link_id AND m.is_deleted = 0",
        f"--  WHERE l.is_deleted = 0 AND l.station = {sql_quote(station)} AND l.link_key = {sql_quote(link_key)}",
        "--  GROUP BY l.station, l.link_key, l.link_id, l.host, l.port;",
        f"-- SELECT COUNT(*) AS devices FROM iec_device WHERE is_deleted = 0 AND station = {sql_quote(station)};",
    ]
    with open(path, "w") as f:
        f.write("\n".join(lines) + "\n")


def main():
    global STATION, DEPT_CODE
    pre = argparse.ArgumentParser(add_help=False)
    pre.add_argument("--config", default=os.getenv("IEC_PRESET_CONFIG", ""))
    pre_args, _ = pre.parse_known_args()
    cfg = load_config(pre_args.config)

    def pick(key, env_key=None, default=None):
        if key in cfg:
            return cfg[key]
        if env_key and env_key in os.environ:
            return os.environ[env_key]
        return default

    parser = argparse.ArgumentParser(
        description="生成 IEC 104 测试环境预设设备与点位 SQL（默认 330KV 场站）。",
        epilog=(
            "示例：复制 scripts/iec_preset_config.example.json 为本地忽略配置后执行 "
            "python3 scripts/iec_preset_seed.py --config scripts/iec_preset.local.json "
            "--sql-out model/sql/init_104_point_330kv.sql"
        ),
    )
    parser.add_argument("--config", default=pre_args.config,
                        help="本地 JSON 配置文件（放置 IP/账号/数据库等连接信息，不入库）")
    parser.add_argument("--out-dir", default=pick("out_dir", default=""),
                        help="可选，输出 devices.tsv/points.tsv 的目录")
    parser.add_argument("--sql-out", default=pick("sql_out", default=""),
                        help="可选，输出初始化 SQL 文件")
    parser.add_argument("--station", default=pick("station", default=STATION),
                        help="业务站点标识（默认 330KV）")
    parser.add_argument("--link-key", default=pick("link_key", default="330kv-link-1"),
                        help="从站链路稳定业务键")
    parser.add_argument("--link-id", default=pick("link_id", default=""),
                        help="可选，不传则由 link-key 推导")
    parser.add_argument("--link-host", default=pick("link_host", "IEC_PRESET_LINK_HOST", ""),
                        help="从站 host（通过配置/环境变量传入，不入库）")
    parser.add_argument("--link-port", type=int, default=pick("link_port", default=12404),
                        help="从站 port")
    parser.add_argument("--coa", type=int, default=pick("coa", default=1), help="公共地址")
    parser.add_argument("--dept-code", default=pick("dept_code", default=DEPT_CODE),
                        help="机构编码")
    parser.add_argument("--voltages", default=pick("voltages", default=",".join(map(str, DEFAULT_VOLTAGES))),
                        help="电压等级列表，从高到低，逗号分隔（默认 330,110,35,10）")
    parser.add_argument("--line-counts", default=pick("line_counts", default=",".join(map(str, DEFAULT_LINE_COUNTS))),
                        help="各电压等级出线数量，与 --voltages 对应（默认 30,54,60,96）")
    parser.add_argument("--transformers", type=int, default=pick("transformers", default=DEFAULT_TRANSFORMERS),
                        help="主变数量（默认 4）")
    parser.add_argument("--capacitors", type=int, default=pick("capacitors", default=DEFAULT_CAPACITORS),
                        help="电容器组数量（默认 12）")
    parser.add_argument("--reactors", type=int, default=pick("reactors", default=DEFAULT_REACTORS),
                        help="电抗器数量（默认 4）")
    parser.add_argument("--station-transformers", type=int,
                        default=pick("station_transformers", default=DEFAULT_STATION_TRANSFORMERS),
                        help="站用变数量（默认 4）")
    parser.add_argument("--db-type", type=normalize_db_type,
                        default=pick("db_type", "DB_TYPE", "mysql"),
                        help="关系库 SQL 方言：mysql、postgres 或 opengauss（默认 mysql）")
    args = parser.parse_args()

    STATION = args.station
    DEPT_CODE = args.dept_code
    configure_layout(
        voltages=args.voltages,
        line_counts=args.line_counts,
        transformers=args.transformers,
        capacitors=args.capacitors,
        reactors=args.reactors,
        station_transformers=args.station_transformers,
    )
    points, devices = generate()
    if args.out_dir:
        os.makedirs(args.out_dir, exist_ok=True)
        with open(os.path.join(args.out_dir, "devices.tsv"), "w") as f:
            f.write("device_id\tdevice_name\tdevice_type\tdept_code\n")
            for device_id, (name, device_type) in sorted(devices.items()):
                f.write(f"{device_id}\t{name}\t{device_type}\t{DEPT_CODE}\n")
        with open(os.path.join(args.out_dir, "points.tsv"), "w") as f:
            f.write("ioa\tpoint_name\tdevice_id\tbusiness_type\tpoint_type\n")
            for ioa, name, device_id, bt, point_type in points:
                f.write(f"{ioa}\t{name}\t{device_id}\t{bt}\t{point_type}\n")
    if args.sql_out:
        write_sql(args.sql_out, points, devices, station=args.station, dept_code=args.dept_code,
                  link_key=args.link_key, link_id=args.link_id, host=args.link_host,
                  port=args.link_port, coa=args.coa, db_type=args.db_type)
        print(f"sql written: {args.sql_out}")
    bt_dist = collections.Counter(p[3] for p in points)
    dt_dist = collections.Counter(d[1] for d in devices.values())
    print(
        f"generated station={args.station} points={len(points)} devices={len(devices)} "
        f"business_types={dict(bt_dist)} device_types={dict(dt_dist)}"
    )
    # preview representative bindings at several hierarchy levels
    by_ioa = {p[0]: p for p in points}
    for ioa in (100, 175, 176, 2000, 2023, 2700, 2300):
        if ioa in by_ioa:
            p = by_ioa[ioa]
            print(f"  ioa={ioa} device={devices[p[2]][0]} name={p[1]}")


if __name__ == "__main__":
    main()
