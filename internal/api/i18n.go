package api

import (
	"net/http"
	"strings"
)

// Error teen bhasha me: {error, code}. Bhasha X-Platform-Language
// ya Accept-Language se; pehchan na ho to English.
var errorTexts = map[string][3]string{
	// code: {en, hi, zh}
	"bad_request":       {"Invalid request", "Galat anurodh", "请求无效"},
	"unauthorized":      {"Please log in", "Kripya login karein", "请先登录"},
	"forbidden":         {"Not allowed", "Iski anumati nahi hai", "不允许此操作"},
	"not_found":         {"Not found", "Nahi mila", "未找到"},
	"invalid_login":     {"Email or password is wrong", "Email ya password galat hai", "邮箱或密码错误"},
	"email_taken":       {"This email is already registered", "Ye email pehle se darj hai", "该邮箱已被注册"},
	"phone_taken":       {"This number is already linked to another account", "Ye number dusre khate se juda hai", "该号码已绑定其他账号"},
	"weak_password":     {"Password must be at least 8 characters", "Password kam se kam 8 akshar ka ho", "密码至少需要 8 个字符"},
	"signup_closed":     {"Sign-up is currently closed", "Abhi naya khata band hai", "目前暂停注册"},
	"maintenance":       {"Service is under maintenance, please try later", "Service ki dekhbhal chal rahi hai, baad me koshish karein", "服务维护中，请稍后再试"},
	"account_disabled":  {"This account is disabled", "Ye khata band hai", "该账号已被停用"},
	"number_not_ready":  {"Link your number first; tasks need a connected number", "Pehle number jodein; task ke liye juda number chahiye", "请先绑定号码；任务需要已连接的号码"},
	"number_restricted": {"Your number is restricted, tasks are paused", "Aapke number par rok hai, task ruke hain", "您的号码受到限制，任务已暂停"},
	"already_claimed":   {"You have already taken this task", "Aap ye task pehle le chuke hain", "您已领取过此任务"},
	"task_full":         {"All places for this task are taken", "Is task ke saare sthan bhar gaye", "此任务名额已满"},
	"task_closed":       {"This task is closed", "Ye task band hai", "此任务已关闭"},
	"rate_limited":      {"Task limit reached, please wait", "Task ki seema poori ho gayi, kuch der rukein", "已达到任务上限，请稍后再试"},
	"too_many_attempts": {"Too many attempts, please wait", "Bahut zyada koshish ho gayi, kuch der rukein", "尝试次数过多，请稍后再试"},
	"insufficient":      {"Wallet balance is not enough", "Wallet me rakam kam hai", "钱包余额不足"},
	"below_minimum":     {"Amount is below the minimum withdrawal", "Rakam kam-se-kam nikaasi se kam hai", "金额低于最低提现额"},
	"wallet_frozen":     {"Wallet is on hold, please contact support", "Wallet roka hua hai, sahayata se sampark karein", "钱包已被冻结，请联系客服"},
	"bad_state":         {"This cannot be done in the current state", "Maujooda sthiti me ye nahi ho sakta", "当前状态下无法执行此操作"},
	"gateway_error":     {"Message service is unavailable, please try again", "Message service uplabdh nahi hai, dobara koshish karein", "消息服务暂时不可用，请重试"},
	"gateway_not_set":   {"Message service is not configured yet", "Message service abhi tay nahi hai", "消息服务尚未配置"},
	"already_linked":    {"Number is already linked", "Number pehle se juda hai", "号码已绑定"},
	"invalid_phone":     {"Enter the number with country code, digits only", "Number desh-code ke saath sirf ank me likhein", "请输入带国家代码的纯数字号码"},
	"server_error":      {"Something went wrong, please try again", "Kuch gadbad ho gayi, dobara koshish karein", "出了点问题，请重试"},
	"bad_signature":     {"Invalid signature", "Dastakhat galat hai", "签名无效"},
}

func langOf(r *http.Request) int {
	for _, h := range []string{r.Header.Get("X-Platform-Language"), r.Header.Get("Accept-Language")} {
		h = strings.ToLower(strings.TrimSpace(h))
		switch {
		case strings.HasPrefix(h, "hi"):
			return 1
		case strings.HasPrefix(h, "zh"):
			return 2
		case strings.HasPrefix(h, "en"):
			return 0
		}
	}
	return 0
}

func errorText(r *http.Request, code string) string {
	texts, ok := errorTexts[code]
	if !ok {
		texts = errorTexts["server_error"]
	}
	return texts[langOf(r)]
}
