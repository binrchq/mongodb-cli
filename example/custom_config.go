package main

import (
	"fmt"
	"log"
	"os"
	"time"

	mongodbcli "binrc.com/dbcli/mongodb-cli"
)

type Terminal struct {
	*os.File
}

func (t *Terminal) Read(p []byte) (n int, error) {
	return os.Stdin.Read(p)
}

func (t *Terminal) Write(p []byte) (n int, error) {
	return os.Stdout.Write(p)
}

func main() {
	term := &Terminal{os.Stdout}

	config := &mongodbcli.Config{
		Host:     "localhost",
		Port:     27017,
		Username: "admin",
		Password: "password",
		Database: "testdb",

		// 认证配置
		AuthSource: "admin", // 认证数据库

		// 副本集配置
		// ReplicaSet: "rs0",

		// 超时配置
		ConnectTimeout:         15 * time.Second, // 连接超时
		ServerSelectionTimeout: 15 * time.Second, // 服务器选择超时
		SocketTimeout:          60 * time.Second, // Socket 超时

		// 连接池配置
		MaxPoolSize:     200,             // 最大连接池大小
		MinPoolSize:     10,              // 最小连接池大小
		MaxConnIdleTime: 5 * time.Minute, // 最大连接空闲时间

		// 重试配置
		RetryWrites: true, // 重试写入
		RetryReads:  true, // 重试读取

		// 连接模式
		Direct: false, // 直接连接（非集群模式）

		// TLS 配置
		// TLS: true,

		// 自定义参数
		CustomParams: "w=majority&journal=true",
	}

	cli := mongodbcli.NewCLIWithConfig(term, config)

	if err := cli.Connect(); err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer cli.Close()

	fmt.Println("Connected with custom config!")

	if err := cli.Start(); err != nil {
		log.Fatalf("CLI error: %v", err)
	}
}


