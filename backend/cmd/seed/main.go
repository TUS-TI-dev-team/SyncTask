// seed コマンドは開発時および結合テスト用のシードデータをデータベースに投入します。
//
// 使い方:
//
//	go run ./cmd/seed                                 # 開発用データ (dev) の不足分のみ投入 (冪等)
//	go run ./cmd/seed --force                         # 全削除してから開発用データ (dev) を再投入
//	go run ./cmd/seed --profile=logout-test --force   # 全削除してからログアウト結合テスト用データを再投入
//
// DB 接続先は backend 本体と同様に環境変数 (DB_HOST / DB_PORT / DB_USER /
// DB_PASSWORD / DB_NAME / DB_SSLMODE) で指定します。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"synctask/backend/config"
	"synctask/backend/db"
	"synctask/backend/db/seed"
)

func main() {
	force := flag.Bool("force", false, "既存のシード対象データを全件削除してから再投入する")
	profile := flag.String("profile", string(seed.ProfileDev), "投入するシードプロファイル (dev / logout-test)")
	flag.Parse()

	if err := run(seed.Profile(*profile), *force); err != nil {
		log.Fatalf("seed command failed: %v", err)
	}
}

func run(profile seed.Profile, force bool) error {
	if err := seed.ValidateProfile(profile); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	// スキーマが未適用の場合に備え、まずマイグレーションを実行する。
	if err := db.Migrate(cfg.DB); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}

	database, err := db.Connect(cfg.DB)
	if err != nil {
		return fmt.Errorf("database connection failed: %w", err)
	}
	defer database.Close()

	if err := seed.RunProfile(ctx, database, profile, force); err != nil {
		return fmt.Errorf("seed failed: %w", err)
	}

	if force {
		fmt.Printf("シードデータ (profile=%s) の全削除&再投入が完了しました。\n", profile)
	} else {
		fmt.Printf("シードデータ (profile=%s) の投入が完了しました。\n", profile)
	}
	return nil
}
