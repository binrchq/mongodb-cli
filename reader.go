package mongodb

import (
	"io"

	"github.com/chzyer/readline"
)

// Reader 命令行读取器
type Reader struct {
	rl *readline.Instance
}

// NewReader 创建新的读取器
func NewReader(term Terminal) *Reader {
	rl, err := readline.NewEx(&readline.Config{
		Prompt:          "", // Prompt 由 CLI 控制
		InterruptPrompt: "^C",
		EOFPrompt:       "exit",
		Stdin:           term,
		Stdout:          term,
	})
	if err != nil {
		// 如果创建失败，使用基本的输入输出
		panic(err)
	}
	return &Reader{rl: rl}
}

// ReadLine 读取一行输入
func (r *Reader) ReadLine() (string, error) {
	line, err := r.rl.Readline()
	if err == readline.ErrInterrupt {
		// Ctrl+C - 返回空行，继续
		return "", nil
	} else if err == io.EOF {
		// Ctrl+D - 退出
		return "exit", nil
	}
	return line, err
}

// Close 关闭读取器
func (r *Reader) Close() error {
	return r.rl.Close()
}

