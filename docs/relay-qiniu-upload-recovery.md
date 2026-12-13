# Relay 七牛上传的进度与恢复

`xfer upload <文件|目录|镜像> [七牛前缀]`、镜像列表、默认 `files/` / `images/` key 规则以及 `OVERWRITE=1` 的显式覆盖入口保持不变。SSH 上传继续使用原生 SSH pipeline。

七牛上传会先把本次输入复制为私有快照，再上传快照。状态位于 Xfer 数据目录的 `workflow/uploads/`，身份包含源的绝对路径（镜像使用源引用）、完整内容 SHA256 清单、配置指纹和目标前缀。同名但不同来源、凭据或目标不会共用断点；内容改变即使大小和 mtime 相同也不会复用旧状态。准备与恢复校验需要读取完整输入，失败状态还会占用一份输入大小的磁盘空间；重启准备快照时暂时需要额外一份空间。

普通文件低于 8 MiB 使用 qshell `fput`，其余使用 `rput` 的 resume v2。`THREAD_COUNT` 保持同时上传文件数的含义（默认 4，必须为正整数），每个文件独立确认并保存完成收据；大文件的分片并发保持所选工具默认值。相同目标 key 在当前 Xfer 数据目录内使用进程锁，取消或退出会自动释放；不同目标可以同时上传。

准备阶段只接受普通文件及目标为普通文件的符号链接，拒绝 FIFO、设备、socket 等条目；Unix 打开时使用非阻塞标志并在打开后再次校验类型。目录上传在创建快照前解析源、数据根和上传状态根的实际路径，以文件系统身份逐级检查祖先，拒绝源目录包含 Xfer 数据目录或上传状态根的布局，避免上传本次产生的内部状态；普通路径、符号链接、大小写物理别名及尚未创建的状态尾路径遵循相同边界，不统一转成小写。

不再向终端转发 qshell 的文件计数百分比。每 5 秒输出耗时；若能验证当前 SDK recorder 的文件身份、时间、分片范围和确认记录，则显示已确认的字节，否则显示等待分片确认。所有字节已确认也仍需等待七牛确认对象完成，只有 qshell 正常退出且返回明确成功结果后才显示上传完成。

每个文件最多启动 3 次上传命令，退避为 1 秒、2 秒。只重试明确的临时传输错误或临时服务状态，未知错误、认证错误、配置错误和对象冲突直接失败；qshell / SDK 自身仍有有限的 HTTP 请求重试。取消会中止当前任务的子进程组及退避，退出 130，不自动重新上传。网络请求本身仍遵循所选 qshell 的传输超时，不增加一个整份上传的总 deadline。

失败与取消保留快照、有效分片记录和成功文件收据。由于 SDK 会在发送对象完成请求前删除原始 recorder，执行器还会原子保留最近观察到的有效记录，在失败或取消后恢复它。终止时尚未落入有效记录的在途分片可能需要重发；服务端已完成但客户端未收到确认时会明确报错，默认的 insert-only 保护继续阻止覆盖，不能仅凭网络静默判定成功。

成功后默认仅清理本次快照与私有工具状态；`DELETE_LOCAL_AFTER_UPLOAD=0` 会保留它们。旧失败状态不会自动删除，因为它可能仍包含可用断点。私有 qshell workspace 及诊断日志可能含账号或上传 token，上传状态的父目录权限为 0700，勿公开整个状态目录。原始输入不会由此逻辑删除。

本地隔离回归使用实际 CLI 和实际 qshell，将该任务的 HTTP 流量导向本地 fixture，不触碰真实七牛对象：

```sh
go build -o ./dist/xfer-upload-candidate ./apps/relay
python3 apps/relay/scripts/test-upload-resume.py identity ./dist/upload-identity-proof
python3 apps/relay/scripts/test-upload-resume.py suite ./dist/xfer-upload-candidate ./dist/upload-resume-proof
python3 apps/relay/scripts/test-upload-boundaries.py ./dist/xfer-upload-candidate ./dist/upload-boundary-proof
```

fixture 生成唯一 300 MiB 随机文件，验证已确认分片不重发、重启后完整下载 SHA256、源改变、有限重试、永久失败、主动取消、并发锁、目录收据和覆盖保护。实际云服务、计费、云端上传会话过期和非本机平台需要各自的独立验收，不能由 fixture 结果推导。
