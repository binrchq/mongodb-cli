package mongodb

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Terminal 终端接口，用于输入输出
type Terminal interface {
	io.Reader
	io.Writer
}

// Config MongoDB 连接配置
type Config struct {
	Host                   string
	Port                   int
	Username               string
	Password               string
	Database               string
	AuthSource             string        // 认证数据库，默认 admin
	ReplicaSet             string        // 副本集名称
	ConnectTimeout         time.Duration // 连接超时，默认 10s
	ServerSelectionTimeout time.Duration // 服务器选择超时，默认 10s
	SocketTimeout          time.Duration // Socket 超时，默认 30s
	MaxPoolSize            int           // 最大连接池大小，默认 100
	MinPoolSize            int           // 最小连接池大小，默认 0
	MaxConnIdleTime        time.Duration // 最大连接空闲时间，默认 0
	RetryWrites            bool          // 是否重试写入，默认 true
	RetryReads             bool          // 是否重试读取，默认 true
	Direct                 bool          // 是否直接连接，默认 false
	TLS                    bool          // 是否启用 TLS，默认 false
	CustomParams           string        // 自定义参数，如 "param1=value1&param2=value2"
}

// CLI MongoDB 交互式命令行客户端
type CLI struct {
	term          Terminal
	config        *Config
	client        *mongo.Client
	db            *mongo.Database
	reader        *Reader
	serverInfo    ServerInfo
	timingEnabled bool
	prettyPrint   bool   // 美化输出
	currentColl   string // 当前集合
	database      string
}

// ServerInfo MongoDB 服务器信息
type ServerInfo struct {
	Version       string
	GitVersion    string
	Architecture  string
	MaxBsonSize   int32
	Uptime        float64
	Connections   int32
}

// NewCLI 创建新的 MongoDB CLI 实例（兼容旧接口）
func NewCLI(term Terminal, host string, port int, username, password, database string) *CLI {
	config := &Config{
		Host:                   host,
		Port:                   port,
		Username:               username,
		Password:               password,
		Database:               database,
		AuthSource:             "admin",
		ConnectTimeout:         10 * time.Second,
		ServerSelectionTimeout: 10 * time.Second,
		SocketTimeout:          30 * time.Second,
		MaxPoolSize:            100,
		MinPoolSize:            0,
		RetryWrites:            true,
		RetryReads:             true,
	}
	return NewCLIWithConfig(term, config)
}

// NewCLIWithConfig 使用配置创建 MongoDB CLI 实例
func NewCLIWithConfig(term Terminal, config *Config) *CLI {
	// 设置默认值
	if config.AuthSource == "" {
		config.AuthSource = "admin"
	}
	if config.ConnectTimeout == 0 {
		config.ConnectTimeout = 10 * time.Second
	}
	if config.ServerSelectionTimeout == 0 {
		config.ServerSelectionTimeout = 10 * time.Second
	}
	if config.SocketTimeout == 0 {
		config.SocketTimeout = 30 * time.Second
	}
	if config.MaxPoolSize == 0 {
		config.MaxPoolSize = 100
	}

	return &CLI{
		term:        term,
		config:      config,
		database:    config.Database,
		reader:      NewReader(term),
		prettyPrint: true,
	}
}

// Connect 连接到 MongoDB
func (c *CLI) Connect() error {
	ctx, cancel := context.WithTimeout(context.Background(), c.config.ConnectTimeout)
	defer cancel()

	// 构建连接字符串
	var uri string
	if c.config.Username != "" && c.config.Password != "" {
		uri = fmt.Sprintf("mongodb://%s:%s@%s:%d/%s?authSource=%s",
			c.config.Username, c.config.Password, c.config.Host, c.config.Port, c.config.Database, c.config.AuthSource)
	} else {
		uri = fmt.Sprintf("mongodb://%s:%d/%s", c.config.Host, c.config.Port, c.config.Database)
	}

	// 添加可选参数
	if c.config.ReplicaSet != "" {
		uri += "&replicaSet=" + c.config.ReplicaSet
	}
	if c.config.TLS {
		uri += "&tls=true"
	}
	if c.config.Direct {
		uri += "&directConnection=true"
	}
	if c.config.RetryWrites {
		uri += "&retryWrites=true"
	}
	if c.config.RetryReads {
		uri += "&retryReads=true"
	}
	if c.config.CustomParams != "" {
		uri += "&" + c.config.CustomParams
	}

	clientOptions := options.Client().ApplyURI(uri)
	clientOptions.SetConnectTimeout(c.config.ConnectTimeout)
	clientOptions.SetServerSelectionTimeout(c.config.ServerSelectionTimeout)
	clientOptions.SetSocketTimeout(c.config.SocketTimeout)
	clientOptions.SetMaxPoolSize(uint64(c.config.MaxPoolSize))
	clientOptions.SetMinPoolSize(uint64(c.config.MinPoolSize))
	if c.config.MaxConnIdleTime > 0 {
		clientOptions.SetMaxConnIdleTime(c.config.MaxConnIdleTime)
	}

	var err error
	c.client, err = mongo.Connect(ctx, clientOptions)
	if err != nil {
		return err
	}

	// 测试连接
	if err := c.client.Ping(ctx, nil); err != nil {
		return err
	}

	c.db = c.client.Database(c.database)

	// 获取服务器信息
	c.fetchServerInfo()

	// 显示欢迎信息
	c.showWelcome()

	return nil
}

// fetchServerInfo 获取服务器信息
func (c *CLI) fetchServerInfo() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var result bson.M
	err := c.db.RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&result)
	if err == nil {
		if version, ok := result["version"].(string); ok {
			c.serverInfo.Version = version
		}
		if gitVersion, ok := result["gitVersion"].(string); ok {
			c.serverInfo.GitVersion = gitVersion
		}
		if maxBsonSize, ok := result["maxBsonObjectSize"].(int32); ok {
			c.serverInfo.MaxBsonSize = maxBsonSize
		}
	}

	// 获取服务器状态
	err = c.db.RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}}).Decode(&result)
	if err == nil {
		if uptime, ok := result["uptime"].(float64); ok {
			c.serverInfo.Uptime = uptime
		}
		if conns, ok := result["connections"].(bson.M); ok {
			if current, ok := conns["current"].(int32); ok {
				c.serverInfo.Connections = current
			}
		}
	}
}

// showWelcome 显示欢迎信息
func (c *CLI) showWelcome() {
	fmt.Fprintf(c.term, "MongoDB shell version v%s\n", c.serverInfo.Version)
	fmt.Fprintf(c.term, "connecting to: mongodb://%s:%d/%s\n", c.config.Host, c.config.Port, c.database)
	fmt.Fprintf(c.term, "MongoDB server version: %s\n", c.serverInfo.Version)
	if c.config.ReplicaSet != "" {
		fmt.Fprintf(c.term, "Replica Set: %s\n", c.config.ReplicaSet)
	}
	fmt.Fprintf(c.term, "\n")
}

// Start 启动交互式命令行
func (c *CLI) Start() error {
	for {
		prompt := c.getPrompt()
		fmt.Fprintf(c.term, prompt)

		line, err := c.reader.ReadLine()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// 处理特殊命令
		if c.handleSpecialCommand(line) {
			if strings.ToLower(line) == "exit" || strings.ToLower(line) == "quit" {
				return nil
			}
			continue
		}

		// 执行 MongoDB 命令
		c.executeCommand(line)
	}
}

// getPrompt 获取提示符
func (c *CLI) getPrompt() string {
	if c.currentColl != "" {
		return fmt.Sprintf("%s.%s> ", c.database, c.currentColl)
	}
	return fmt.Sprintf("%s> ", c.database)
}

// handleSpecialCommand 处理特殊命令
func (c *CLI) handleSpecialCommand(cmd string) bool {
	cmdLower := strings.ToLower(strings.TrimSpace(cmd))

	// Exit
	if cmdLower == "exit" || cmdLower == "quit" {
		fmt.Fprintf(c.term, "bye\n")
		return true
	}

	// Help
	if cmdLower == "help" {
		c.showHelp()
		return true
	}

	// Show databases
	if cmdLower == "show dbs" || cmdLower == "show databases" {
		c.showDatabases()
		return true
	}

	// Show collections
	if cmdLower == "show collections" || cmdLower == "show tables" {
		c.showCollections()
		return true
	}

	// Show users
	if cmdLower == "show users" {
		c.showUsers()
		return true
	}

	// Use database
	if strings.HasPrefix(cmdLower, "use ") {
		parts := strings.Fields(cmd)
		if len(parts) >= 2 {
			c.useDatabase(parts[1])
		}
		return true
	}

	// Toggle pretty print
	if cmdLower == "pretty" {
		c.prettyPrint = !c.prettyPrint
		if c.prettyPrint {
			fmt.Fprintf(c.term, "Pretty print enabled\n")
		} else {
			fmt.Fprintf(c.term, "Pretty print disabled\n")
		}
		return true
	}

	// Timing
	if cmdLower == "timing" {
		c.timingEnabled = !c.timingEnabled
		if c.timingEnabled {
			fmt.Fprintf(c.term, "Timing enabled\n")
		} else {
			fmt.Fprintf(c.term, "Timing disabled\n")
		}
		return true
	}

	// Clear
	if cmdLower == "clear" || cmdLower == "cls" {
		fmt.Fprintf(c.term, "\033[2J\033[H")
		return true
	}

	return false
}

// executeCommand 执行 MongoDB 命令
func (c *CLI) executeCommand(line string) {
	startTime := time.Now()

	// 简化的命令解析
	// 支持常见的 MongoDB shell 命令

	// db.collection.find()
	if strings.HasPrefix(line, "db.") {
		c.executeDBCommand(line)
	} else {
		// 尝试作为 JSON 解析并执行
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		var cmdDoc bson.D
		err := bson.UnmarshalExtJSON([]byte(line), false, &cmdDoc)
		if err != nil {
			fmt.Fprintf(c.term, "Error: Invalid command syntax\n")
			fmt.Fprintf(c.term, "Try 'help' for available commands\n\n")
			return
		}

		var result bson.M
		err = c.db.RunCommand(ctx, cmdDoc).Decode(&result)
		if err != nil {
			fmt.Fprintf(c.term, "Error: %v\n\n", err)
			return
		}

		c.printResult(result)
	}

	if c.timingEnabled {
		elapsed := time.Since(startTime).Seconds() * 1000
		fmt.Fprintf(c.term, "(%.2f ms)\n", elapsed)
	}
}

// executeDBCommand 执行 db.collection.operation() 格式的命令
func (c *CLI) executeDBCommand(line string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 移除 "db."
	line = strings.TrimPrefix(line, "db.")

	// 解析集合名和操作
	parts := strings.SplitN(line, ".", 2)
	if len(parts) < 2 {
		fmt.Fprintf(c.term, "Error: Invalid command format\n\n")
		return
	}

	collName := parts[0]
	operation := parts[1]

	collection := c.db.Collection(collName)

	// 解析操作
	if strings.HasPrefix(operation, "find(") {
		c.executeFindCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "findOne(") {
		c.executeFindOneCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "insertOne(") {
		c.executeInsertOneCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "insertMany(") {
		c.executeInsertManyCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "updateOne(") {
		c.executeUpdateOneCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "updateMany(") {
		c.executeUpdateManyCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "deleteOne(") {
		c.executeDeleteOneCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "deleteMany(") {
		c.executeDeleteManyCommand(ctx, collection, operation)
	} else if strings.HasPrefix(operation, "count(") {
		c.executeCountCommand(ctx, collection, operation)
	} else if operation == "count()" {
		count, err := collection.CountDocuments(ctx, bson.D{})
		if err != nil {
			fmt.Fprintf(c.term, "Error: %v\n\n", err)
			return
		}
		fmt.Fprintf(c.term, "%d\n\n", count)
	} else {
		fmt.Fprintf(c.term, "Error: Unknown operation: %s\n\n", operation)
	}
}

// executeFindCommand 执行 find 命令
func (c *CLI) executeFindCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	// 简化解析，假设格式为 find() 或 find({query})
	query := bson.D{}

	// 尝试提取查询条件
	if strings.Contains(operation, "{") {
		start := strings.Index(operation, "{")
		end := strings.LastIndex(operation, "}")
		if end > start {
			queryStr := operation[start : end+1]
			bson.UnmarshalExtJSON([]byte(queryStr), false, &query)
		}
	}

	cursor, err := coll.Find(ctx, query, options.Find().SetLimit(20))
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}
	defer cursor.Close(ctx)

	var results []bson.M
	if err := cursor.All(ctx, &results); err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	if len(results) == 0 {
		fmt.Fprintf(c.term, "(empty result set)\n\n")
		return
	}

	for _, result := range results {
		c.printResult(result)
	}
}

// executeFindOneCommand 执行 findOne 命令
func (c *CLI) executeFindOneCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	query := bson.D{}

	if strings.Contains(operation, "{") {
		start := strings.Index(operation, "{")
		end := strings.LastIndex(operation, "}")
		if end > start {
			queryStr := operation[start : end+1]
			bson.UnmarshalExtJSON([]byte(queryStr), false, &query)
		}
	}

	var result bson.M
	err := coll.FindOne(ctx, query).Decode(&result)
	if err == mongo.ErrNoDocuments {
		fmt.Fprintf(c.term, "null\n\n")
		return
	}
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	c.printResult(result)
}

// executeInsertOneCommand 执行 insertOne 命令
func (c *CLI) executeInsertOneCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	start := strings.Index(operation, "{")
	end := strings.LastIndex(operation, "}")
	if end <= start {
		fmt.Fprintf(c.term, "Error: Invalid document format\n\n")
		return
	}

	docStr := operation[start : end+1]
	var doc bson.M
	err := bson.UnmarshalExtJSON([]byte(docStr), false, &doc)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	result, err := coll.InsertOne(ctx, doc)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	fmt.Fprintf(c.term, "{ \"acknowledged\" : true, \"insertedId\" : ObjectId(\"%v\") }\n\n", result.InsertedID)
}

// executeInsertManyCommand 执行 insertMany 命令
func (c *CLI) executeInsertManyCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	start := strings.Index(operation, "[")
	end := strings.LastIndex(operation, "]")
	if end <= start {
		fmt.Fprintf(c.term, "Error: Invalid documents format\n\n")
		return
	}

	docsStr := operation[start : end+1]
	var docs []interface{}
	err := bson.UnmarshalExtJSON([]byte(docsStr), false, &docs)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	result, err := coll.InsertMany(ctx, docs)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	fmt.Fprintf(c.term, "{ \"acknowledged\" : true, \"insertedIds\" : %v }\n\n", result.InsertedIDs)
}

// executeUpdateOneCommand 执行 updateOne 命令
func (c *CLI) executeUpdateOneCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	// 简化实现
	fmt.Fprintf(c.term, "updateOne: Command parsing not fully implemented\n")
	fmt.Fprintf(c.term, "Use: db.runCommand({update: \"collection\", updates: [...]})\n\n")
}

// executeUpdateManyCommand 执行 updateMany 命令
func (c *CLI) executeUpdateManyCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	fmt.Fprintf(c.term, "updateMany: Command parsing not fully implemented\n")
	fmt.Fprintf(c.term, "Use: db.runCommand({update: \"collection\", updates: [...]})\n\n")
}

// executeDeleteOneCommand 执行 deleteOne 命令
func (c *CLI) executeDeleteOneCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	start := strings.Index(operation, "{")
	end := strings.LastIndex(operation, "}")
	if end <= start {
		fmt.Fprintf(c.term, "Error: Invalid filter format\n\n")
		return
	}

	filterStr := operation[start : end+1]
	var filter bson.M
	err := bson.UnmarshalExtJSON([]byte(filterStr), false, &filter)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	result, err := coll.DeleteOne(ctx, filter)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	fmt.Fprintf(c.term, "{ \"acknowledged\" : true, \"deletedCount\" : %d }\n\n", result.DeletedCount)
}

// executeDeleteManyCommand 执行 deleteMany 命令
func (c *CLI) executeDeleteManyCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	start := strings.Index(operation, "{")
	end := strings.LastIndex(operation, "}")
	if end <= start {
		fmt.Fprintf(c.term, "Error: Invalid filter format\n\n")
		return
	}

	filterStr := operation[start : end+1]
	var filter bson.M
	err := bson.UnmarshalExtJSON([]byte(filterStr), false, &filter)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	result, err := coll.DeleteMany(ctx, filter)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	fmt.Fprintf(c.term, "{ \"acknowledged\" : true, \"deletedCount\" : %d }\n\n", result.DeletedCount)
}

// executeCountCommand 执行 count 命令
func (c *CLI) executeCountCommand(ctx context.Context, coll *mongo.Collection, operation string) {
	query := bson.D{}

	if strings.Contains(operation, "{") {
		start := strings.Index(operation, "{")
		end := strings.LastIndex(operation, "}")
		if end > start {
			queryStr := operation[start : end+1]
			bson.UnmarshalExtJSON([]byte(queryStr), false, &query)
		}
	}

	count, err := coll.CountDocuments(ctx, query)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	fmt.Fprintf(c.term, "%d\n\n", count)
}

// printResult 打印结果
func (c *CLI) printResult(result interface{}) {
	if c.prettyPrint {
		c.printPretty(result, 0)
	} else {
		fmt.Fprintf(c.term, "%v\n", result)
	}
	fmt.Fprintf(c.term, "\n")
}

// printPretty 美化打印
func (c *CLI) printPretty(value interface{}, indent int) {
	indentStr := strings.Repeat("  ", indent)

	switch v := value.(type) {
	case bson.M:
		fmt.Fprintf(c.term, "{\n")
		i := 0
		for key, val := range v {
			fmt.Fprintf(c.term, "%s  \"%s\" : ", indentStr, key)
			c.printPretty(val, indent+1)
			i++
			if i < len(v) {
				fmt.Fprintf(c.term, ",")
			}
			fmt.Fprintf(c.term, "\n")
		}
		fmt.Fprintf(c.term, "%s}", indentStr)
	case []interface{}:
		fmt.Fprintf(c.term, "[\n")
		for i, item := range v {
			fmt.Fprintf(c.term, "%s  ", indentStr)
			c.printPretty(item, indent+1)
			if i < len(v)-1 {
				fmt.Fprintf(c.term, ",")
			}
			fmt.Fprintf(c.term, "\n")
		}
		fmt.Fprintf(c.term, "%s]", indentStr)
	case string:
		fmt.Fprintf(c.term, "\"%s\"", v)
	case int, int32, int64:
		fmt.Fprintf(c.term, "%v", v)
	case float32, float64:
		fmt.Fprintf(c.term, "%v", v)
	case bool:
		fmt.Fprintf(c.term, "%v", v)
	case nil:
		fmt.Fprintf(c.term, "null")
	default:
		fmt.Fprintf(c.term, "%v", v)
	}
}

// showDatabases 显示所有数据库
func (c *CLI) showDatabases() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	databases, err := c.client.ListDatabaseNames(ctx, bson.M{})
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	for _, dbName := range databases {
		// 获取数据库大小
		var result bson.M
		db := c.client.Database(dbName)
		err := db.RunCommand(ctx, bson.D{{Key: "dbStats", Value: 1}}).Decode(&result)

		var sizeStr string
		if err == nil {
			if size, ok := result["dataSize"].(int64); ok {
				sizeStr = formatBytes(size)
			} else if size, ok := result["dataSize"].(float64); ok {
				sizeStr = formatBytes(int64(size))
			}
		}

		fmt.Fprintf(c.term, "%-20s %s\n", dbName, sizeStr)
	}
	fmt.Fprintf(c.term, "\n")
}

// showCollections 显示当前数据库的所有集合
func (c *CLI) showCollections() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	collections, err := c.db.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	if len(collections) == 0 {
		fmt.Fprintf(c.term, "(no collections)\n\n")
		return
	}

	for _, collName := range collections {
		fmt.Fprintf(c.term, "%s\n", collName)
	}
	fmt.Fprintf(c.term, "\n")
}

// showUsers 显示当前数据库的用户
func (c *CLI) showUsers() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var result bson.M
	err := c.db.RunCommand(ctx, bson.D{{Key: "usersInfo", Value: 1}}).Decode(&result)
	if err != nil {
		fmt.Fprintf(c.term, "Error: %v\n\n", err)
		return
	}

	c.printResult(result)
}

// useDatabase 切换数据库
func (c *CLI) useDatabase(dbName string) {
	c.database = dbName
	c.db = c.client.Database(dbName)
	fmt.Fprintf(c.term, "switched to db %s\n", dbName)
}

// showHelp 显示帮助信息
func (c *CLI) showHelp() {
	help := `
MongoDB Shell Help
==================

Database Commands:
  show dbs                List all databases
  show databases          List all databases
  use <db>                Switch to database <db>
  show collections        List all collections in current database
  show tables             List all collections in current database
  show users              List users in current database

Collection Operations:
  db.<collection>.find()                Find all documents
  db.<collection>.find({query})         Find documents matching query
  db.<collection>.findOne({query})      Find one document
  db.<collection>.insertOne({doc})      Insert one document
  db.<collection>.insertMany([docs])    Insert multiple documents
  db.<collection>.updateOne(query, update)   Update one document
  db.<collection>.updateMany(query, update)  Update multiple documents
  db.<collection>.deleteOne({query})    Delete one document
  db.<collection>.deleteMany({query})   Delete multiple documents
  db.<collection>.count()               Count all documents
  db.<collection>.count({query})        Count matching documents

Query Examples:
  db.users.find()
  db.users.find({"age": 25})
  db.users.find({"name": "John"})
  db.products.insertOne({"name": "Book", "price": 9.99})
  db.orders.count({"status": "completed"})

Utility Commands:
  help                    Show this help
  exit, quit              Exit MongoDB shell
  clear, cls              Clear screen
  pretty                  Toggle pretty print
  timing                  Toggle timing of commands

Tips:
- Use pretty print for better readability
- All queries are limited to 20 results by default
- Use CTRL+C to cancel long-running queries

For full MongoDB documentation, visit: https://docs.mongodb.com
`
	fmt.Fprintf(c.term, help)
}

// Close 关闭 MongoDB 连接
func (c *CLI) Close() error {
	if c.client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return c.client.Disconnect(ctx)
	}
	return nil
}

// formatBytes 格式化字节大小
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// ParseInt 安全地解析整数
func parseInt(s string) int {
	i, _ := strconv.Atoi(s)
	return i
}

