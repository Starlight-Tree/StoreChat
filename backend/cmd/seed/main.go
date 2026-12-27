// seed は、日付の表とデータの情報を DB に入れる。-users-only を付けると、代わりに、ログインを許可するユーザーを作り、
// 公開しているテストアカウントの覚えている設定を消す（docs/adr/0077-remembered-answers.md）。
// 一覧と日次のデータは入れない（システムのファイルから、バッチが配る。docs/adr/0046-source-systems.md）。
// 店長は担当の店舗を指すので、店舗が配られた後に作る。
// パスワードで入るユーザーは、Identity Platform にも作る（docs/adr/0029-identity-platform-login.md）。
//
//	DATABASE_URL   PostgreSQL の接続先
//	IDENTITY_PLATFORM_PROJECT_ID  ログインの GCP プロジェクト ID
//	DEMO_EMAIL     作るユーザーのメールアドレス
//	DEMO_PASSWORD  そのパスワード（8 文字以上）。どちらかが空なら、ユーザーは作らない
//	DEMO_NAME      そのユーザーの表示名。空なら、メールアドレスの @ より前（docs/adr/0049-display-name.md）
//	MANAGER_EMAIL     作る店長のメールアドレス。空なら、店長は作らない
//	MANAGER_PASSWORD  そのパスワード（8 文字以上）
//	MANAGER_STORE_ID  担当の店舗の番号
//	MANAGER_NAME      店長の表示名。空なら、メールアドレスの @ より前
//	GOOGLE_LOGIN_USERS  役割を指定する Google アカウント。"メール:hq" か "メール:manager:店舗の ID" を、カンマで区切る。省くと作らない
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	firebase "firebase.google.com/go/v4"
	fbauth "firebase.google.com/go/v4/auth"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/auth"

	authpg "storechat/internal/auth/postgres"
	"storechat/internal/db"
	"storechat/internal/logging"
	preferencepg "storechat/internal/preference/postgres"
	"storechat/internal/seed"
)

func main() {
	logging.Setup()
	usersOnly := flag.Bool("users-only", false, "ユーザーだけを作る")
	flag.Parse()
	if err := run(context.Background(), *usersOnly); err != nil {
		logging.Fatal(err)
	}
}

func run(ctx context.Context, usersOnly bool) error {
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	// 利用者は、ここでは作らない。店長は担当の店舗を指すので、店舗が配られた後に -users-only で作る
	if !usersOnly {
		return loadData(ctx, pool)
	}

	var identity *fbauth.Client
	if os.Getenv("DEMO_PASSWORD") != "" || os.Getenv("MANAGER_PASSWORD") != "" {
		identity, err = newIdentityClient(ctx)
		if err != nil {
			return err
		}
	}
	if err := saveUser(ctx, pool, identity, os.Getenv("DEMO_EMAIL"), os.Getenv("DEMO_PASSWORD")); err != nil {
		return err
	}
	if err := saveManager(ctx, pool, identity, os.Getenv("MANAGER_EMAIL"), os.Getenv("MANAGER_PASSWORD"), os.Getenv("MANAGER_STORE_ID")); err != nil {
		return err
	}
	if err := saveDisplayName(ctx, pool, os.Getenv("DEMO_EMAIL"), os.Getenv("DEMO_NAME")); err != nil {
		return err
	}
	if err := saveDisplayName(ctx, pool, os.Getenv("MANAGER_EMAIL"), os.Getenv("MANAGER_NAME")); err != nil {
		return err
	}
	if err := saveGoogleUsers(ctx, pool, os.Getenv("GOOGLE_LOGIN_USERS")); err != nil {
		return err
	}
	// だれでも入れるアカウントなので、ほかの人が覚えさせた設定を残さない
	preferences := preferencepg.New(pool)
	for _, name := range []string{"DEMO_EMAIL", "MANAGER_EMAIL"} {
		if err := preferences.Reset(ctx, os.Getenv(name)); err != nil {
			return err
		}
	}
	return nil
}

// saveDisplayName は、テストアカウントの表示名を決める（docs/adr/0049-display-name.md）。名前が空なら、何もしない。
// ユーザーを作らなかったとき（パスワードが空など）は、名前も入れない。
func saveDisplayName(ctx context.Context, pool *pgxpool.Pool, email, name string) error {
	if email == "" || name == "" {
		return nil
	}
	err := authpg.NewUsers(pool).SaveDisplayName(ctx, email, name)
	if errors.Is(err, auth.ErrUnknownUser) {
		slog.Info("ユーザーがいないので、表示名は入れません。")
		return nil
	}
	return err
}

// newIdentityClient は、パスワードのユーザーを作る Admin SDK のクライアント。
func newIdentityClient(ctx context.Context) (*fbauth.Client, error) {
	projectID := os.Getenv("IDENTITY_PLATFORM_PROJECT_ID")
	if projectID == "" {
		return nil, fmt.Errorf("IDENTITY_PLATFORM_PROJECT_ID がありません")
	}
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
	if err != nil {
		return nil, fmt.Errorf("Identity Platform に接続できません: %w", err)
	}
	return app.Auth(ctx)
}

// upsertPassword は、email のユーザーを、Identity Platform に作る。あれば、パスワードを入れ直す（冪等）。
func upsertPassword(ctx context.Context, client *fbauth.Client, email, password string) error {
	existing, err := client.GetUserByEmail(ctx, email)
	if fbauth.IsUserNotFound(err) {
		_, err := client.CreateUser(ctx, (&fbauth.UserToCreate{}).Email(email).Password(password).EmailVerified(true))
		return err
	}
	if err != nil {
		return fmt.Errorf("Identity Platform のユーザーを調べられません: %w", err)
	}
	_, err = client.UpdateUser(ctx, existing.UID, (&fbauth.UserToUpdate{}).Password(password).EmailVerified(true))
	return err
}

func saveManager(ctx context.Context, pool *pgxpool.Pool, identity *fbauth.Client, email, password, store string) error {
	if email == "" {
		return nil
	}
	if len(password) < 8 {
		return fmt.Errorf("MANAGER_PASSWORD は 8 文字以上にしてください")
	}
	storeID, err := strconv.Atoi(store)
	if err != nil {
		return fmt.Errorf("MANAGER_STORE_ID は店舗の番号にしてください")
	}
	if err := requireStore(ctx, pool, storeID); err != nil {
		return err
	}
	if err := upsertPassword(ctx, identity, email, password); err != nil {
		return err
	}
	if err := authpg.NewUsers(pool).SaveManager(ctx, email, auth.SignInPassword, storeID); err != nil {
		return err
	}
	slog.Info("店長のユーザーを作りました。")
	return nil
}

// requireStore は、担当の店舗が、アプリの DB に配られていることを確かめる。
func requireStore(ctx context.Context, pool *pgxpool.Pool, storeID int) error {
	var exists bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM stores WHERE store_id = $1)", storeID).Scan(&exists); err != nil {
		return fmt.Errorf("店舗を調べられません: %w", err)
	}
	if !exists {
		return fmt.Errorf("店舗 %d が、まだ配られていません。先に、バッチ（手元では batch local）を流してください", storeID)
	}
	return nil
}

func loadData(ctx context.Context, pool *pgxpool.Pool) error {
	started := time.Now()
	slog.Info("日付の表を作っています。")
	err := seed.Load(ctx, pool, seed.Calendar(seed.Default()), time.Now())
	if errors.Is(err, seed.ErrNotEmpty) {
		slog.Info("データはすでにあります。変えません。")
		return nil
	}
	if err != nil {
		return err
	}
	slog.Info("日付の表とデータの情報を入れました。", "took", time.Since(started).Round(time.Second).String())
	return nil
}

func saveUser(ctx context.Context, pool *pgxpool.Pool, identity *fbauth.Client, email, password string) error {
	if email == "" || password == "" {
		slog.Info("DEMO_EMAIL か DEMO_PASSWORD が空なので、ユーザーは作りません。")
		return nil
	}
	if len(password) < 8 {
		return fmt.Errorf("DEMO_PASSWORD は 8 文字以上にしてください")
	}
	if err := upsertPassword(ctx, identity, email, password); err != nil {
		return err
	}
	if err := authpg.NewUsers(pool).Save(ctx, email, auth.SignInPassword); err != nil {
		return err
	}
	slog.Info("ユーザーを作りました。")
	return nil
}

// saveGoogleUsers は、役割を指定した Google アカウントをアプリの DB に作る。Identity Platform には作らない
// （Google 自身が IdP なので、初めてのログインで Identity Platform が自動で作る）。
// エラーはジョブのログに残るので、項目の値（メールアドレス）は書かず、何番目の項目かだけを書く。
func saveGoogleUsers(ctx context.Context, pool *pgxpool.Pool, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	users := authpg.NewUsers(pool)
	count := 0
	for i, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ":")
		email := strings.TrimSpace(parts[0])
		if email == "" {
			return fmt.Errorf("GOOGLE_LOGIN_USERS の %d 番目のメールアドレスが空です", i+1)
		}
		switch len(parts) {
		case 2:
			if parts[1] != "hq" {
				return fmt.Errorf("GOOGLE_LOGIN_USERS の %d 番目の役割は hq にしてください", i+1)
			}
			if err := users.Save(ctx, email, auth.SignInGoogle); err != nil {
				return err
			}
		case 3:
			if parts[1] != "manager" {
				return fmt.Errorf("GOOGLE_LOGIN_USERS の %d 番目の役割は manager にしてください", i+1)
			}
			storeID, err := strconv.Atoi(parts[2])
			if err != nil {
				return fmt.Errorf("GOOGLE_LOGIN_USERS の %d 番目の店舗の番号が読めません", i+1)
			}
			if err := requireStore(ctx, pool, storeID); err != nil {
				return err
			}
			if err := users.SaveManager(ctx, email, auth.SignInGoogle, storeID); err != nil {
				return err
			}
		default:
			return fmt.Errorf("GOOGLE_LOGIN_USERS の %d 番目の形が読めません", i+1)
		}
		count++
	}
	slog.Info("Google アカウントの役割を指定しました。", "count", count)
	return nil
}
