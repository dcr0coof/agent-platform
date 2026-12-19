// Command qweather generates an offline key pair or tests an already configured
// weather account without starting a model or touching conversation history.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dcr0coof/agent-platform/internal/config"
	"github.com/dcr0coof/agent-platform/internal/tool/builtin"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "keygen":
		if err := generate(args[1]); err != nil {
			return err
		}
		fmt.Println("已生成密钥。仅将 ed25519-public.pem 全文粘贴到和风控制台，切勿上传 ed25519-private.pem。")
		return nil
	case len(args) == 1 && args[0] == "check":
		cfg, err := config.Load("")
		if err != nil {
			return err
		}
		if cfg.Weather.PrivateKeyFile == "" {
			return errors.New("请先通过环境变量配置和风 JWT")
		}
		weather, err := builtin.NewConfiguredWeather(cfg.Weather)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err = weather.Execute(ctx, map[string]any{"city": "101210101", "type": "forecast"})
		if err != nil {
			return err
		}
		fmt.Println("和风 JWT 实连成功，已查询杭州地点并解析三天预报接口的响应。")
		return nil
	default:
		return errors.New("用法：qweather keygen <新目录的绝对路径> 或 qweather check")
	}
}

func generate(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("请指定仓库外的新目录绝对路径")
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return errors.New("无法新建密钥目录。请检查父目录和权限，已有目录不会被覆盖")
	}
	for _, item := range []struct {
		name, kind string
		der        []byte
	}{
		{"ed25519-private.pem", "PRIVATE KEY", privDER},
		{"ed25519-public.pem", "PUBLIC KEY", pubDER},
	} {
		file, err := os.OpenFile(filepath.Join(dir, item.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return fmt.Errorf("创建 %s 失败，请勿使用未完成的密钥对", item.name)
		}
		writeErr := pem.Encode(file, &pem.Block{Type: item.kind, Bytes: item.der})
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			return errors.New("写入密钥失败，请勿使用未完成的密钥对")
		}
	}
	return nil
}
