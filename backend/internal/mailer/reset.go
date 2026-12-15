package mailer

import (
	"fmt"
	"log"
	"net/url"
	"strings"
)

// ResetLink builds the app link that opens the "set a new password" screen.
// The Flutter web app uses hash routes.
func ResetLink(appURL, token string) string {
	return strings.TrimRight(appURL, "/") + "/#/reset-password?token=" + url.QueryEscape(token)
}

// ResetMessage is the password-reset email (Thai first, English below).
func ResetMessage(to, link string) Message {
	body := fmt.Sprintf(`สวัสดีครับ/ค่ะ

มีคำขอรีเซ็ตรหัสผ่านสำหรับบัญชี AB Learning ของคุณ
กดลิงก์ด้านล่างเพื่อตั้งรหัสผ่านใหม่ (ใช้ได้ภายใน 1 ชั่วโมง และใช้ได้ครั้งเดียว):

%s

ถ้าคุณไม่ได้ขอรีเซ็ตรหัสผ่าน ไม่ต้องทำอะไร รหัสผ่านเดิมยังใช้ได้ตามปกติ

---
Someone asked to reset the password for your AB Learning account.
Open the link above within 1 hour to choose a new password.
If it wasn't you, ignore this email.
`, link)
	return Message{To: to, Subject: "รีเซ็ตรหัสผ่าน AB Learning", Body: body}
}

// ResetNotifier returns a function that emails reset links in the
// background, so the forgot-password endpoint answers in the same time
// whether or not the account exists. Failures are logged without the token.
func ResetNotifier(s Sender, appURL string) func(email, token string) {
	return func(email, token string) {
		msg := ResetMessage(email, ResetLink(appURL, token))
		go func() {
			if err := s.Send(msg); err != nil {
				log.Printf("mailer: password reset email failed: %v", err)
			}
		}()
	}
}
