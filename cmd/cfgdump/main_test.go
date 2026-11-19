package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"testing"
)

func TestLookup(t *testing.T) {
	cfg := map[string]any{
		"name": "demo",
		"server": map[string]any{
			"port": 8080,
			"tls":  map[string]any{"enabled": true},
		},
		"tags": []any{"a", "b"},
	}

	tests := []struct {
		name    string
		key     string
		want    any
		wantErr bool
	}{
		{name: "顶层", key: "name", want: "demo"},
		{name: "两层", key: "server.port", want: 8080},
		{name: "三层", key: "server.tls.enabled", want: true},
		{name: "取到的是 map", key: "server.tls", want: map[string]any{"enabled": true}},
		{name: "取到的是切片", key: "tags", want: []any{"a", "b"}},
		{name: "空 key 返回整份配置", key: "", want: cfg},
		{name: "顶层不存在", key: "nope", wantErr: true},
		{name: "中间层不存在", key: "server.nope.enabled", wantErr: true},
		{name: "穿过了不是 map 的值", key: "name.first", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := lookup(cfg, tt.key)
			if (err != nil) != tt.wantErr {
				t.Fatalf("lookup(%q) err = %v, wantErr %v", tt.key, err, tt.wantErr)
			}
			if tt.wantErr {
				if !errors.Is(err, errKeyNotFound) {
					t.Fatalf("lookup(%q) err = %v, 应该能被 errors.Is 识别为 errKeyNotFound", tt.key, err)
				}
				return
			}
			// map 和切片不能用 == 比，用 reflect.DeepEqual
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("lookup(%q) = %#v, want %#v", tt.key, got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name   string
		format string
		data   string
		want   bool
	}{
		{
			name:   "json 正常",
			data:   `{"server":{"port":8080}}`,
			format: "json",
			want:   true,
		},
		{
			name:   "yaml 正常",
			data:   "server:\n  port: 8080\n",
			want:   true,
			format: "yaml",
		},
		{
			name:   "yml 正常",
			data:   "server:\n  port: 8080\n",
			want:   true,
			format: "yml",
		},
		{
			name:   "不认识的格式",
			data:   `{"server":{"port":8080}}`,
			format: "jason",
			want:   false,
		},
		{
			name:   "解析错误",
			data:   `{bad`,
			format: "json",
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := parse(tt.format, []byte(tt.data))
			// if 里写的是"不符合预期"的情况：实际成功与否（err == nil）和期望（tt.want）不一致
			if (err == nil) != tt.want {
				t.Fatalf("parse(%q, %q) err = %v, 期望成功 = %v", tt.format, tt.data, err, tt.want)
			}
			// 期望失败的用例到这里就验证完了：出错时 m 应该是 nil，不用再往下查内容
			if !tt.want {
				if m != nil {
					t.Fatalf("parse(%q, %q) 出错时应该返回 nil map，got %#v", tt.format, tt.data, m)
				}
				return
			}

			v, err := lookup(m, "server.port")
			if err != nil {
				t.Fatalf("parse(%q, %q) 之后 lookup(%q) err = %v", tt.format, tt.data, "server.port", err)
			}
			if fmt.Sprint(v) != "8080" {
				t.Fatalf("parse(%q, %q) server.port = %#v, want 8080", tt.format, tt.data, v)
			}
		})
	}
}

func TestApplyEnv(t *testing.T) {
	tests := []struct {
		name    string
		prefix  string
		environ []string
		key     string // 调完 applyEnv 之后查这个位置
		want    any    // 期望查到的值
	}{
		// 第一类：改了。查被改的位置，期望新值（环境变量的值永远是字符串）
		{
			name:    "覆盖已有的值",
			prefix:  "APP",
			environ: []string{"APP_SERVER_PORT=9090"},
			key:     "server.port",
			want:    "9090",
		},
		{
			name:    "路径不存在时新建",
			prefix:  "APP",
			environ: []string{"APP_DB_HOST=localhost"},
			key:     "db.host",
			want:    "localhost",
		},
		{
			name:    "值里带等号，只按第一个等号切",
			prefix:  "APP",
			environ: []string{"APP_DSN=a=b"},
			key:     "dsn",
			want:    "a=b",
		},
		{
			name:    "值的大小写原样保留",
			prefix:  "APP",
			environ: []string{"APP_NAME=Demo"},
			key:     "name",
			want:    "Demo",
		},
		{
			name:    "多个变量里只有带前缀的生效",
			prefix:  "APP",
			environ: []string{"HOME=/root", "APP_SERVER_PORT=9090", "PATH=/bin"},
			key:     "server.port",
			want:    "9090",
		},
		// 第二类：没改。查 server.port，期望还是原来的整数 8080
		{
			name:    "不带前缀的变量被忽略",
			prefix:  "APP",
			environ: []string{"HOME=/root"},
			key:     "server.port",
			want:    8080,
		},
		{
			name:    "前缀相似但不同的被忽略",
			prefix:  "APP",
			environ: []string{"APPLE_SERVER_PORT=9090"},
			key:     "server.port",
			want:    8080,
		},
		{
			name:    "prefix 为空串时什么都不做",
			prefix:  "",
			environ: []string{"APP_SERVER_PORT=9090", "_SERVER_PORT=9090"},
			key:     "server.port",
			want:    8080,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// applyEnv 会改传进去的 map，所以每个用例在这里建一份新的，不能挪到循环外面共用
			cfg := map[string]any{
				"server": map[string]any{"port": 8080},
			}
			applyEnv(cfg, tt.prefix, tt.environ)

			got, err := lookup(cfg, tt.key)
			if err != nil {
				t.Fatalf("applyEnv(prefix=%q, %q) 之后 lookup(%q) err = %v", tt.prefix, tt.environ, tt.key, err)
			}
			if got != tt.want {
				t.Fatalf("applyEnv(prefix=%q, %q) 之后 %s = %#v, want %#v", tt.prefix, tt.environ, tt.key, got, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	const (
		jsonFile = "testdata/config.json"
		yamlFile = "testdata/config.yaml"
	)
	tests := []struct {
		name      string
		path      string
		key       string
		envPrefix string
		environ   []string
		want      string // 期望的完整输出
		wantErr   error  // 期望出错时填哨兵错误，用 errors.Is 比；nil 表示期望成功
	}{
		{name: "字符串原样输出，没有引号", path: jsonFile, key: "name", want: "demo\n"},
		{name: "数字 json", path: jsonFile, key: "server.port", want: "8080\n"},
		{name: "数字 yaml，和 json 结果一样", path: yamlFile, key: "server.port", want: "8080\n"},
		{name: "布尔", path: yamlFile, key: "server.tls.enabled", want: "true\n"},
		{name: "map 输出成带缩进的 JSON", path: yamlFile, key: "server.tls", want: "{\n  \"enabled\": true\n}\n"},
		{name: "切片输出成带缩进的 JSON", path: jsonFile, key: "tags", want: "[\n  \"a\",\n  \"b\"\n]\n"},
		{
			name: "环境变量覆盖", path: jsonFile, key: "server.port",
			envPrefix: "APP", environ: []string{"APP_SERVER_PORT=9090"},
			want: "9090\n",
		},
		{
			name: "没给 env-prefix 时环境变量不生效", path: jsonFile, key: "server.port",
			environ: []string{"APP_SERVER_PORT=9090"},
			want:    "8080\n",
		},
		{name: "文件不存在", path: "testdata/nope.json", key: "name", wantErr: fs.ErrNotExist},
		{name: "key 不存在", path: jsonFile, key: "server.nope", wantErr: errKeyNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer // 当作 out 传进去，run 写的东西都留在这里
			err := run(tt.path, tt.key, tt.envPrefix, tt.environ, &buf)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("run(%q, key=%q) err = %v, 应该能被 errors.Is 识别为 %v", tt.path, tt.key, err, tt.wantErr)
				}
				if buf.Len() != 0 {
					t.Fatalf("run(%q, key=%q) 出错时不应该有输出，got %q", tt.path, tt.key, buf.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("run(%q, key=%q) err = %v", tt.path, tt.key, err)
			}
			if got := buf.String(); got != tt.want {
				t.Fatalf("run(%q, key=%q) 输出 %q, want %q", tt.path, tt.key, got, tt.want)
			}
		})
	}
}

// 不认识的扩展名单独测：错误不是哨兵错误，只要求有 error 且没有输出。
func TestRun_UnknownFormat(t *testing.T) {
	var buf bytes.Buffer
	err := run("../../go.mod", "", "", nil, &buf)
	if err == nil {
		t.Fatalf("run(go.mod) 应该因为扩展名不认识而出错，got 输出 %q", buf.String())
	}
	if buf.Len() != 0 {
		t.Fatalf("出错时不应该有输出，got %q", buf.String())
	}
}
