package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"terax_server/config"
	secretvault "terax_server/internal/kit/secret_vault"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	fs := flag.NewFlagSet("vault_seal "+sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	domain := fs.String("domain", config.ConfigVaultDomain, "secret vault isolation domain")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}

	switch sub {
	case "keygen":
		hexKey, err := secretvault.GenerateMasterKeyHex()
		if err != nil {
			fmt.Fprintf(stderr, "keygen error: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, hexKey)
		return 0

	case "seal":
		plain, err := readInputValue(fs.Args(), stdin)
		if err != nil || plain == "" {
			fmt.Fprintf(stderr, "seal error: provide plaintext via argument or stdin\n")
			return 2
		}
		enc, err := secretvault.ProtectWithDomain(plain, *domain)
		if err != nil {
			fmt.Fprintf(stderr, "seal error: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, enc)
		return 0

	case "unseal":
		cipherText, err := readInputValue(fs.Args(), stdin)
		if err != nil || cipherText == "" {
			fmt.Fprintf(stderr, "unseal error: provide ciphertext via argument or stdin\n")
			return 2
		}
		plain, err := secretvault.UnprotectWithDomain(cipherText, *domain)
		if err != nil {
			fmt.Fprintf(stderr, "unseal error: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, plain)
		return 0

	default:
		printUsage(stderr)
		return 2
	}
}

func readInputValue(positional []string, stdin io.Reader) (string, error) {
	if len(positional) > 0 {
		return strings.TrimSpace(strings.Join(positional, " ")), nil
	}
	br := bufio.NewReader(stdin)
	raw, err := io.ReadAll(br)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "TeraX Secret Vault CLI (dpapi:v1: / local:v2: / vault:v1:)")
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  go run ./cmd/vault_seal keygen                          # 生成 256 位随机 TERAX_VAULT_MASTER_KEY")
	fmt.Fprintln(w, "  echo -n 'my-secret' | go run ./cmd/vault_seal seal      # 加密明文为配置密文（默认域 terax.config.v1）")
	fmt.Fprintln(w, "  echo -n 'vault:v1:...' | go run ./cmd/vault_seal unseal # 解密验证密文")
}
