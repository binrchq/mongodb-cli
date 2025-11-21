# MongoDB CLI 使用示例

## 文件说明

- `basic_usage.go` - 基本使用
- `custom_config.go` - 自定义配置

## 运行

```bash
go run basic_usage.go
go run custom_config.go
```

## 配置参数

- `Host` - MongoDB 服务器地址
- `Port` - 端口（默认 27017）
- `Username` - 用户名
- `Password` - 密码
- `Database` - 数据库名
- `AuthSource` - 认证数据库（默认 admin）
- `ReplicaSet` - 副本集名称
- `ConnectTimeout` - 连接超时
- `ServerSelectionTimeout` - 服务器选择超时
- `SocketTimeout` - Socket 超时
- `MaxPoolSize` - 最大连接池大小
- `MinPoolSize` - 最小连接池大小
- `RetryWrites` - 重试写入
- `RetryReads` - 重试读取
- `TLS` - 启用 TLS

## 支持的命令

### 数据库命令
- `show dbs` - 列出数据库
- `use <db>` - 切换数据库
- `show collections` - 列出集合

### 集合操作
```javascript
db.users.find()
db.users.find({"age": 25})
db.users.findOne({"name": "John"})
db.users.insertOne({"name": "Alice", "age": 30})
db.users.deleteOne({"name": "Alice"})
db.users.count()
```

### 特殊命令
- `help` - 帮助
- `exit` / `quit` - 退出
- `pretty` - 切换美化输出
- `timing` - 切换计时


