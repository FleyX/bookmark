package accounts

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func validEmail(address string) bool {
	parsed, err := mail.ParseAddress(address)
	return err == nil && parsed.Address == address
}

type SMTP struct{ Host, Port, Username, Password string }

func (m SMTP) Send(ctx context.Context, to, subject, body string) error {
	if m.Host == "" || !validEmail(m.Username) || !validEmail(to) {
		return errors.New("邮件配置或地址无效")
	}
	port := m.Port
	if port == "" {
		port = "465"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(m.Host, port))
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	config := &tls.Config{ServerName: m.Host}
	if port == "465" {
		conn = tls.Client(conn, config)
	}
	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if port != "465" {
		if err = client.StartTLS(config); err != nil {
			return err
		}
	}
	if err = client.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
		return err
	}
	if err = client.Mail(m.Username); err != nil {
		return err
	}
	if err = client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n",
		m.Username, to, mime.BEncoding.Encode("UTF-8", subject), body)
	if err != nil {
		return err
	}
	return w.Close()
}

func (s *Service) send(ctx context.Context, email, subject, body string) error {
	if s.Mail == nil || s.Mail(ctx, email, subject, body) != nil {
		return failure("发送邮件失败")
	}
	return nil
}

func (s *Service) UpdateEmail(ctx context.Context, id int64, old *string, email string) error {
	switch {
	case old == nil:
		return form("参数不为空")
	case strings.TrimSpace(email) == "":
		return form("请输入邮箱")
	case len([]rune(email)) > 40:
		return form("邮箱最多40个字符")
	case !validEmail(email):
		return form("请输入有效邮箱地址")
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		hash, err := lockPassword(ctx, tx, id)
		if err != nil {
			return err
		}
		if !matches(hash, *old) {
			return failure("密码校验失败，无法更新email")
		}
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE lower(email)=lower($1))", email).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return failure("邮箱已经被注册")
		}
		host, err := url.Parse(s.Host)
		if err != nil || host.Host == "" || (host.Scheme != "https" && host.Scheme != "http") {
			return failure("发送邮件失败")
		}
		secret := randomID()
		link := strings.TrimRight(s.Host, "/") + "/public/verifyEmail?key=" + secret
		if err = s.send(ctx, email, "验证邮箱", "请在24小时内访问以下链接验证邮箱：\r\n"+link); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO email_changes(user_id,secret_hash,email,new_email,expires_at)
 SELECT user_id,$2,email,$3,clock_timestamp()+interval '1 day' FROM users WHERE user_id=$1
 ON CONFLICT(user_id) DO UPDATE SET email=excluded.email,new_email=excluded.new_email,
 secret_hash=excluded.secret_hash,expires_at=excluded.expires_at`, id, digest(secret), email)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE users SET new_email=$1 WHERE user_id=$2", email, id)
		return err
	})
}

func (s *Service) VerifyEmail(ctx context.Context, secret string) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		// Serialize with issuance before reading the current link. A previous
		// link must fail even if its replacement has the same target address.
		err := tx.QueryRow(ctx, `SELECT u.user_id FROM users u JOIN email_changes c USING(user_id)
        WHERE c.secret_hash=$1 FOR UPDATE OF u`, digest(secret)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return failure("验证链接已失效，请重新申请")
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `UPDATE users u SET email=u.new_email,new_email='' FROM email_changes c
 WHERE c.secret_hash=$1 AND c.expires_at>clock_timestamp() AND u.user_id=c.user_id
 AND u.email=c.email AND u.new_email=c.new_email RETURNING u.user_id`, digest(secret)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return failure("验证链接已失效，请重新申请")
		}
		if duplicate(err) == "users_email" {
			return failure("邮箱已经被注册")
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM email_changes WHERE user_id=$1", id)
		return err
	})
}
