// cfgdump 读取 JSON 或 YAML 配置文件，打印整份配置或其中一个嵌套值。
//
// 用法：
//
//	go run ./cmd/cfgdump cmd/cfgdump/testdata/config.yaml
//	go run ./cmd/cfgdump -key server.port cmd/cfgdump/testdata/config.json
//	APP_SERVER_PORT=9090 go run ./cmd/cfgdump -env-prefix APP -key server.port cmd/cfgdump/testdata/config.json
//
// 行为：
//   - 按扩展名选解析器：.json 用 encoding/json，.yaml 和 .yml 用第三方 YAML 库，其他扩展名报错
//   - -key a.b.c 按点号一层层往下取；不给 -key 就打印整份配置
//   - -env-prefix APP 打开环境变量覆盖：APP_SERVER_PORT=9090 覆盖 server.port，值一律当字符串
//   - 输出：值是字符串就原样打印一行；其他类型（数字、布尔、map、切片）打印成带缩进的 JSON
//   - 文件打不开、解析失败、key 不存在时错误写到 stderr，退出码 1；参数错误退出码 2
//
// 结构：parse、applyEnv、lookup 是纯函数，run 把它们串起来，main 只做参数解析和退出码。
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// errKeyNotFound 表示 -key 指的路径在配置里不存在。
// lookup 返回的错误要能被 errors.Is(err, errKeyNotFound) 识别，同时文字里带上是哪个 key。
var errKeyNotFound = errors.New("key not found")

// parse 把 data 解析成 map。format 是 "json"、"yaml" 或 "yml"，其他值返回 error。
// 解析失败的 error 要原样返回或用 %w 包装。
func parse(format string, data []byte) (map[string]any, error) {

	m := make(map[string]any)
	switch format {
	case "yaml", "yml":
		if err := yaml.Unmarshal(data, &m); err != nil {
			return nil, err
		}
	case "json":
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown format %q", format)
	}
	return m, nil
}

// applyEnv 用环境变量覆盖 cfg 里的值，直接改 cfg。
// environ 是 os.Environ() 那种 "KEY=VALUE" 形式的切片，作为参数传进来是为了测试时不用真的改环境变量。
//
// 规则：变量名去掉 prefix 加下划线之后，转小写，下划线换成点，就是要覆盖的路径：
//
//	prefix="APP"  "APP_SERVER_PORT=9090"  ->  cfg["server"]["port"] = "9090"
//
// 中间那层不存在（或者不是 map）就新建一个 map。不带这个前缀的变量忽略。prefix 是空串时什么都不做。
// 已知局限：key 本身带下划线（比如 max_conns）时没法覆盖，这里不处理。
func applyEnv(cfg map[string]any, prefix string, environ []string) {

	if prefix == "" {
		return
	}
	for _, env := range environ {
		name, value, ok := strings.Cut(env, "=")
		if !ok {
			continue
		}
		rest, ok := strings.CutPrefix(name, prefix+"_")
		if !ok {
			continue
		}
		parts := strings.Split(strings.ToLower(rest), "_")
		last := len(parts) - 1
		cur := cfg
		for _, seg := range parts[:last] {
			next, ok := cur[seg].(map[string]any)
			if !ok {
				next = make(map[string]any)
				cur[seg] = next
			}
			cur = next
		}
		cur[parts[last]] = value
	}
}

// lookup 按点号分隔的 key 在 cfg 里逐层往下找，返回找到的值。
// key 是空串时返回整个 cfg。
// 某一层不存在，或者还没走完就遇到了不是 map 的值，返回包装了 errKeyNotFound 的 error。
func lookup(cfg map[string]any, key string) (any, error) {
	if key == "" {
		return cfg, nil
	}
	parts := strings.Split(key, ".")
	var cur any = cfg
	for _, seg := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("key %q: value before segment %q is not a map: %w", key, seg, errKeyNotFound)
		}
		value, ok := m[seg]
		if !ok {
			return nil, fmt.Errorf("key %q: segment %q: %w", key, seg, errKeyNotFound)
		}
		cur = value
	}
	return cur, nil
}

// run 读文件、解析、套用环境变量覆盖、取值、写到 out。
func run(path, key, envPrefix string, environ []string, out io.Writer) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// 拿到扩展名，比如 .json、.yml
	ext := filepath.Ext(path)
	// 去掉开头的点号
	format := strings.TrimPrefix(ext, ".")
	// 按格式解析
	m, err := parse(format, data)
	if err != nil {
		return err
	}

	// 环境变量覆盖
	applyEnv(m, envPrefix, environ)
	// 按 key 取值
	value, err := lookup(m, key)
	if err != nil {
		return err
	}
	switch v := value.(type) {
	case string:
		_, err := fmt.Fprintln(out, v)
		if err != nil {
			return err
		}
	default:
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, string(b))
		if err != nil {
			return err
		}
	}
	return nil
}

func main() {
	key := flag.String("key", "", "点号分隔的路径，比如 server.port；不给就打印整份配置")
	envPrefix := flag.String("env-prefix", "", "环境变量前缀，比如 APP；不给就不做覆盖")
	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: cfgdump [-key a.b.c] [-env-prefix APP] <file>")
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *key, *envPrefix, os.Environ(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "cfgdump:", err)
		os.Exit(1)
	}
}
