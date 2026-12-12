package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"zoo-go/internal/payment"
)

// Preflight diagnostic CLI for WeChat Pay APIv3 JSAPI configuration.
// Usage:
//   set -a; source .env.local; set +a; go run ./cmd/tool-wechat-pay-check -live
func main() {
	liveProbe := flag.Bool("live", false, "send a harmless signed GET probe to api.mch.weixin.qq.com to verify merchant RSA auth")
	certPath := flag.String("cert", "", "optional path to apiclient_cert.pem to cross-check WECHAT_PAY_SERIAL_NO")
	flag.Parse()

	cfg := payment.Config{
		AppID:                  os.Getenv("WECHAT_APP_ID"),
		MchID:                  os.Getenv("WECHAT_MCH_ID"),
		MerchantSerialNo:       os.Getenv("WECHAT_PAY_SERIAL_NO"),
		APIv3Key:               os.Getenv("WECHAT_PAY_API_V3_KEY"),
		MerchantPrivateKeyPath: os.Getenv("WECHAT_PAY_PRIVATE_KEY_PATH"),
		PlatformPublicKeyPath:  os.Getenv("WECHAT_PAY_PLATFORM_PUBLIC_KEY_PATH"),
		PlatformSerialNo:       os.Getenv("WECHAT_PAY_PLATFORM_SERIAL_NO"),
		PaymentNotifyURL:       os.Getenv("WECHAT_PAY_NOTIFY_URL"),
		RefundNotifyURL:        os.Getenv("WECHAT_REFUND_NOTIFY_URL"),
	}

	fmt.Println("=== 微信支付 APIv3 (JSAPI) 配置自检 ===")
	fmt.Printf("AppID:        %s\n", fallback(cfg.AppID, "(未设置)"))
	fmt.Printf("MchID:        %s\n", fallback(cfg.MchID, "(未设置)"))
	fmt.Printf("APIv3 Key:    %d 字节 (要求精确 32 字节)\n", len([]byte(cfg.APIv3Key)))
	fmt.Printf("商户证书序列号: %s\n", fallback(cfg.MerchantSerialNo, "(未设置)"))
	fmt.Printf("商户私钥路径:  %s\n", fallback(cfg.MerchantPrivateKeyPath, "(未设置)"))
	fmt.Printf("平台公钥 ID:   %s\n", fallback(cfg.PlatformSerialNo, "(未设置)"))
	fmt.Printf("平台公钥路径:  %s\n", fallback(cfg.PlatformPublicKeyPath, "(未设置)"))
	fmt.Printf("支付回调 URL:  %s\n", fallback(cfg.PaymentNotifyURL, "(未设置)"))
	fmt.Printf("退款回调 URL:  %s\n", fallback(cfg.RefundNotifyURL, "(默认同支付域名推导)"))

	if strings.TrimSpace(os.Getenv("WECHAT_APP_SECRET")) == "" {
		fmt.Println("[WARN] WECHAT_APP_SECRET 未设置：真机 wx.login 无法换取真实 openid，发起 JSAPI 支付将被拦截")
	} else {
		fmt.Println("[OK]   WECHAT_APP_SECRET 已设置")
	}

	if *certPath != "" {
		if err := checkCertSerial(*certPath, cfg.MerchantSerialNo); err != nil {
			fmt.Printf("[FAIL] 商户证书核对失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[OK]   apiclient_cert.pem 序列号与 WECHAT_PAY_SERIAL_NO 完全一致")
	}

	client, err := payment.NewClient(cfg)
	if err != nil {
		fmt.Printf("[FAIL] 配置校验失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("[OK]   本地配置、32字节 APIv3 密钥、商户私钥 PEM、微信支付公钥 PEM 全部解析通过")

	if !*liveProbe {
		fmt.Println("提示：加上 -live 参数可向 https://api.mch.weixin.qq.com 发起一次无副作用查单探针，实测商户签名是否通过。")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = client.QueryPayment(ctx, "zoo_preflight_probe_nonexistent")
	var apiErr *payment.APIError
	if errors.As(err, &apiErr) && apiErr.IsCode("ORDER_NOT_EXIST", "ORDER_NOT_EXISTS") {
		fmt.Printf("[PASS] 微信支付 APIv3 实网签名认证通过！（微信返回预期 %d %s）\n", apiErr.StatusCode, apiErr.Code)
		return
	}
	if err != nil {
		fmt.Printf("[FAIL] 实网探针报错: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("[PASS] 实网探针调用成功")
}

func checkCertSerial(path, expected string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return errors.New("certificate is not PEM encoded")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	actual := strings.ToUpper(cert.SerialNumber.Text(16))
	if !strings.EqualFold(actual, strings.TrimSpace(expected)) {
		return fmt.Errorf("cert serial=%s, env WECHAT_PAY_SERIAL_NO=%s", actual, expected)
	}
	return nil
}

func fallback(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}
