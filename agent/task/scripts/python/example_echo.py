"""示例脚本：把收到的参数原样打印出来，用来测试 Server → Agent → Python 的整条流程。

内置脚本从标准输入读一份 JSON：
  script     脚本名称
  params     按脚本说明校验过的参数
  shard      {"index": 分片序号, "total": 分片总数}
  execution  {"executionId", "jobId", "attemptId", "attemptNo"}
  workDir    这次执行的目录（跑完删除）
  stateDir   这个脚本跨次保留数据的目录
退出码 0 表示成功，非 0 表示失败；标准输出和标准错误会作为执行日志传回。
"""

import json
import sys


def main() -> int:
    task = json.load(sys.stdin)
    params = task.get("params", {})
    shard = task.get("shard", {})
    print(f"example_echo shard {shard.get('index', 0)}/{shard.get('total', 1)}")
    for _ in range(params.get("repeat", 1)):
        print(params["message"])
    for name in sorted(params):
        if name not in ("message", "repeat"):
            print(f"{name}={params[name]}")
    if params.get("fail"):
        print("example_echo failed on request", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
