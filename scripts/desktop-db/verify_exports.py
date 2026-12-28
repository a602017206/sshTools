"""独立读取桌面端生成的文件，按主键对照所有测试数据。"""

import csv
import json
import re
import sys
from pathlib import Path

root = Path(sys.argv[1])
expected = [(str(i), f"Item{i}", str(i * 2), "no" if i == 1 else "yes") for i in range(1, 33)]
expected.append(("77", "imported", "5", "yes"))
columns = ["id", "title", "score", "flag"]
# 本轮使用固定的纯文本和整数样例，仅检查应用生成的 INSERT 模板。
insert = re.compile(r"""INSERT INTO .*"work_items" .* VALUES \('([0-9]+)', '([a-zA-Z0-9]+)', '([0-9]+)', '(yes|no)'\);""")
for fmt in ("csv", "json", "sql"):
    files = list(root.glob("output-*." + fmt))
    if len(files) != 3:
        raise ValueError(f"预期三个库各导出一份 {fmt}，实际 {len(files)} 份")
    for path in files:
        with path.open(encoding="utf-8-sig", newline="") as source:
            if fmt == "sql":
                rows = [insert.fullmatch(line.rstrip()).groups() for line in source]
            else:
                records = csv.DictReader(source) if fmt == "csv" else json.load(source)
                rows = [tuple(record[key] for key in columns) for record in records]
        if sorted(rows) != sorted(expected):
            raise ValueError(f"{path.name} 行数或内容不一致")
    print(f"三个库的 {fmt} 导出各 33 行，内容一致")
