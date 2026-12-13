"""SPDX-License-Identifier: Apache-2.0
Illustrative Railway container usage. No account or billing access.
Prices checked at https://docs.railway.com/pricing/plans on 2026-12-13.
"""
import argparse
from decimal import Decimal as D


def usage(ram, cpu, live, backup, outgoing):
    return D(10) * ram + D(20) * cpu + D("0.15") * (live + backup) + D("0.05") * outgoing


def month(busy_days):
    if not 0 <= busy_days <= 30:
        raise ValueError("use 0 to 30 busy days")
    ordinary = list(map(D, ("0.25", "0.02", "1", "1", "0.10")))
    busy = list(map(D, ("0.75", "0.12", "1.25", "1.75", "0.70")))
    quantities = [(30 - busy_days) * a + busy_days * b for a, b in zip(ordinary, busy)]
    return usage(*(x / 30 for x in quantities[:4]), quantities[4])


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--busy-days", type=int, choices=range(31))
    args = parser.parse_args()
    if [round(month(i), 2) for i in (0, 1, 30)] != list(map(D, ("3.35", "3.62", "11.40"))):
        raise ValueError("pricing regression")
    print("Estimated USD for resources only. No workspace credit deducted.")
    for n in ([args.busy_days] if args.busy_days is not None else [0, 1, 30]):
        print(f"{n:2d} busy days in 30    {month(n):.2f}")
    print(f"One busy day alone    {month(30) / 30:.2f}")
