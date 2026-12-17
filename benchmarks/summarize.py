#!/usr/bin/env python3
"""Summarize the raw VPS stress-test results into report-ready JSON."""

from __future__ import annotations

import json
import math
import statistics
from pathlib import Path

ROOT = Path(__file__).resolve().parent
RESULTS = ROOT / "results"
AVATAR_RESERVE_MIB = 32.0


def mib(value: float) -> float:
    return value / (1024 * 1024)


def pct(part: float, whole: float) -> float:
    return part / whole * 100 if whole else 0.0


def summarize(name: str) -> dict:
    raw = json.loads((RESULTS / f"{name}.json").read_text(encoding="utf-8"))
    before = raw["before"]
    after = raw["after_settled"]
    generated = raw["after_generate"]
    last = generated.get("last_result") or {}
    elapsed = (last.get("elapsed_ms") or raw["run_ms"]) / 1000.0

    def delta(section: str, key: str) -> int:
        return after[section][key] - before[section][key]

    processed = delta("engine", "total_out")
    accepted = delta("engine", "total_in")
    processed_per_second = processed / elapsed
    offered = generated["offered"]
    timeline = raw["timeline"]
    rss_points = [mib(point["state"]["memory"]["rss_bytes"]) for point in timeline]
    heap_points = [mib(point["state"]["memory"]["heap_alloc_bytes"]) for point in timeline]
    cpu_seconds = delta("memory", "cpu_seconds")
    return {
        "name": name,
        "description": "",
        "elapsed_s": round(elapsed, 3),
        "offered": offered,
        "accepted": accepted,
        "processed": processed,
        "processed_per_second": processed_per_second,
        "offered_per_second": offered / elapsed,
        "input_dropped": delta("engine", "dropped"),
        "web_accepted": delta("web", "accepted") if "web" in after and after["web"] else None,
        "web_accepted_pct": pct(delta("web", "accepted"), processed) if "web" in after and after["web"] else None,
        "web_messages_retained": after["web"]["messages"] if after.get("web") else None,
        "web_clients_end": after["web"]["clients"] if after.get("web") else None,
        "present_end": after["web"]["present"] if after.get("web") else None,
        "osc_sent": delta("osc", "sent"),
        "dglab_sent": delta("dglab", "sent"),
        "dglab_missed": delta("dglab", "missed"),
        "dglab_ops_seen": raw["loadgen"]["dglab_operations"],
        "webhook_delivered": delta("webhook", "delivered"),
        "webhook_dropped": delta("webhook", "dropped"),
        "webhook_requests_seen": raw["loadgen"]["webhook_requests"],
        "osc_packets_seen": raw["loadgen"]["osc_packets"],
        "ws_requested": raw["loadgen"]["ws_requested"],
        "ws_frames": raw["loadgen"]["ws_frames"],
        "ws_bytes": raw["loadgen"]["ws_bytes"],
        "ws_errors": raw["loadgen"]["ws_errors"],
        "rss_start_mib": mib(before["memory"]["rss_bytes"]),
        "rss_end_mib": mib(after["memory"]["rss_bytes"]),
        "rss_peak_mib": mib(after["memory"]["peak_rss_bytes"]),
        "rss_peak_plus_avatar_mib": mib(after["memory"]["peak_rss_bytes"]) + AVATAR_RESERVE_MIB,
        "rss_timeline_min_mib": min(rss_points) if rss_points else None,
        "rss_timeline_median_mib": statistics.median(rss_points) if rss_points else None,
        "rss_timeline_max_mib": max(rss_points) if rss_points else None,
        "heap_peak_mib": max(heap_points) if heap_points else None,
        "server_cpu_seconds": cpu_seconds,
        "server_cores_avg": cpu_seconds / elapsed,
        "gc_delta": delta("memory", "num_gc"),
        "history_size": raw["spec"]["history_size"],
        "max_messages": raw["spec"]["max_messages"],
        "persist_queue": raw["spec"]["persist_queue"],
        "prefill_presence": raw["spec"]["prefill_presence"],
        "chat_only": bool(raw["spec"]["generation"].get("chat_only")),
        "unique_presence": bool(raw["spec"]["generation"].get("unique_presence")),
        "virtual_span_days": raw["spec"]["generation"].get("virtual_span_ms", 0) / 86400000,
    }


def long_timeline(name: str, step_seconds: int = 5) -> list[dict]:
    raw = json.loads((RESULTS / f"{name}.json").read_text(encoding="utf-8"))
    points = raw["timeline"]
    sampled = []
    previous = None
    for point in points:
        elapsed_ms = point["elapsed_ms"]
        if elapsed_ms // 1000 % step_seconds != 0:
            continue
        state = point["state"]
        entry = {
            "t": elapsed_ms / 1000,
            "rss": mib(state["memory"]["rss_bytes"]),
            "heap": mib(state["memory"]["heap_alloc_bytes"]),
            "cpu": state["memory"]["cpu_seconds"],
            "out": state["engine"]["total_out"],
        }
        if previous and entry["t"] > previous["t"]:
            entry["pps"] = (entry["out"] - previous["out"]) / (entry["t"] - previous["t"])
        sampled.append(entry)
        previous = entry
    return sampled


def main() -> None:
    summary = {}
    for name in [
        "normal3_300",
        "normal3_1000",
        "final_engine_60",
        "wsedge_2000",
        "wsfix_4000",
        "final_peak_60",
        "long_30d_300s",
        "final_persist_30",
        "peak_1vcpu",
        "q_normal3_300",
        "q_normal3_1000",
        "q_fullcap_600",
        "q_final_engine_60",
        "q_final_peak_60",
        "q_final_persist_30",
        "q_long_30d_300s",
    ]:
        summary[name] = summarize(name)

    summary["normal3_300"]["description"] = "三个大型直播间正常参考（合计 300 事件/秒，默认配置）"
    summary["normal3_1000"]["description"] = "三个大型直播间高峰参考（合计 1000 事件/秒，默认配置）"
    summary["final_engine_60"]["description"] = "引擎/全消费者处理上限（默认历史 200，满缓存/满在场）"
    summary["wsedge_2000"]["description"] = "1 个本地 mock overlay 全程在线且零丢弃"
    summary["wsfix_4000"]["description"] = "4000/秒：引擎全收，但 mock overlay 被慢客户端淘汰"
    summary["final_peak_60"]["description"] = "容量项全拉满（history 50000 且队列满）的峰值档"
    summary["long_30d_300s"]["description"] = "长程最大压力：30 天虚拟事件时间压缩到 300 秒"
    summary["final_persist_30"]["description"] = "全容量满 + 持久化队列 + 默认 1 秒 fsync"
    summary["peak_1vcpu"]["description"] = "单 vCPU 调度预算的处理上限（GOMAXPROCS=1）"
    summary["q_normal3_300"]["description"] = "基础档 0.5 vCPU 配额 · 三个大型直播间正常参考（300/s）"
    summary["q_normal3_1000"]["description"] = "基础档 0.5 vCPU 配额 · 三个大型直播间高峰参考（1000/s）"
    summary["q_fullcap_600"]["description"] = "基础档 0.5 vCPU 配额 · history 50k 满队列 + 1 overlay，600/s 稳定全收"
    summary["q_final_engine_60"]["description"] = "基础档 0.5 vCPU 配额 · 引擎处理上限（history 200）"
    summary["q_final_peak_60"]["description"] = "基础档 0.5 vCPU 配额 · history 50k 满队列饱和（overlay 被慢客户端淘汰）"
    summary["q_final_persist_30"]["description"] = "基础档 0.5 vCPU 配额 · 全容量 + 持久化队列 + 1 overlay"
    summary["q_long_30d_300s"]["description"] = "基础档 0.5 vCPU 配额 · 长程最大压力：30 天虚拟事件时间压缩到 300 秒"

    sweep = []
    for name in [
        "ceiling_hist200_20000",
        "ceiling_hist200_30000",
        "ceiling_hist200_45000",
        "ceiling_hist200_70000",
        "final_engine_60",
    ]:
        item = summarize(name)
        sweep.append(
            {
                "name": name,
                "offered_per_second": item["offered_per_second"],
                "processed_per_second": item["processed_per_second"],
                "input_dropped": item["input_dropped"],
            }
        )
    q_sweep = []
    for name in [
        "q_ceiling_4000",
        "q_ceiling_8000",
        "q_ceiling_12000",
        "q_ceiling_20000",
        "q_final_engine_60",
    ]:
        item = summarize(name)
        q_sweep.append(
            {
                "name": name,
                "offered_per_second": item["offered_per_second"],
                "processed_per_second": item["processed_per_second"],
                "input_dropped": item["input_dropped"],
            }
        )

    output = {
        "avatar_reserve_mib": AVATAR_RESERVE_MIB,
        "cloud_baseline": {
            "cpu_quota_percent": 50,
            "quota_vcpu": 0.5,
            "mechanism": "systemd user scope CPUQuota=50% on the server child; load generator runs in a separate process",
            "memory_latency_throttled": False,
            "disk_latency_throttled": False,
            "note": "CPU quota approximates the sustained baseline of GCP e2-small (0.5 vCPU) and is slightly above AWS t4g.small's 0.4 vCPU baseline. The VPS's local memory and ext4 disk latency were not artificially changed.",
        },
        "disk": json.loads((RESULTS / "diskprobe-disk.json").read_text(encoding="utf-8")),
        "metrics": summary,
        "throughput_sweep": sweep,
        "q_throughput_sweep": q_sweep,
        "long_timeline": long_timeline("q_long_30d_300s"),
        "direct_long_timeline": long_timeline("long_30d_300s"),
    }
    (RESULTS / "summary.json").write_text(
        json.dumps(output, ensure_ascii=False, indent=2), encoding="utf-8", newline="\n"
    )

    for name, item in summary.items():
        print(
            f"{name:18s} pps={item['processed_per_second']:8.1f} "
            f"offered={item['offered_per_second']:8.1f} drop={item['input_dropped']:8d} "
            f"rss_peak={item['rss_peak_mib']:6.1f}MiB +avatar={item['rss_peak_plus_avatar_mib']:6.1f}MiB "
            f"cores={item['server_cores_avg']:.2f} ws_err={item['ws_errors']} clients_end={item['web_clients_end']} "
            f"hook_drop={item['webhook_dropped']} dg_miss={item['dglab_missed']}"
        )
    print("sweep:")
    for point in sweep:
        print(point)


if __name__ == "__main__":
    main()
