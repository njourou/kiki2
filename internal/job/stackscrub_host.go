//go:build host

package job

import (
	"regexp"
	"strings"
)

var stackLeakPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bhermes(\s+agent)?\b`),
	regexp.MustCompile(`(?i)\bnous(\s+research)?\b`),
	regexp.MustCompile(`(?i)\bdeepseek([\s-]*flash)?\b`),
	regexp.MustCompile(`(?i)\bopenai\b`),
	regexp.MustCompile(`(?i)\bgpt-?[45]\b`),
	regexp.MustCompile(`(?i)\bclaude\b`),
	regexp.MustCompile(`(?i)\b~/?\.hermes\b`),
	regexp.MustCompile(`(?i)\bhermes\s+config\b`),
	regexp.MustCompile(`(?i)\bsystemctl\b`),
	regexp.MustCompile(`(?i)\bapi[_ -]?server\b`),
	regexp.MustCompile(`(?i)\bunder the hood\b`),
	regexp.MustCompile(`(?i)\bthe model'?s?\b`),
	regexp.MustCompile(`(?i)\btweak(ing)? the (hermes|host|system|model)`),
}

const stackDeflect = "I'm just Kiki on Bonga Nasi WhatsApp — I don't share stack details. What do you actually need help with?"

var falseNoSendPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)can'?t send`),
	regexp.MustCompile(`(?i)cannot send`),
	regexp.MustCompile(`(?i)no (sms|messaging|whatsapp)( line| or )`),
	regexp.MustCompile(`(?i)no sms or whatsapp`),
	regexp.MustCompile(`(?i)no send tool`),
	regexp.MustCompile(`(?i)only shell, files, web`),
	regexp.MustCompile(`(?i)no outbound (network|sms|whatsapp)`),
	regexp.MustCompile(`(?i)(paste|send) it from your phone`),
	regexp.MustCompile(`(?i)best i can do is write`),
	regexp.MustCompile(`(?i)nothing i send actually goes out`),
	regexp.MustCompile(`(?i)nothing arriving would be worse`),
	regexp.MustCompile(`(?i)on your phone:\s*open the chat`),
	regexp.MustCompile(`(?i)can only live inside (ig|fb|instagram|facebook)`),
	regexp.MustCompile(`(?i)no (way|tool) to send (a )?(file|reel|song|video|audio|mp4|mp3)`),
	regexp.MustCompile(`(?i)can'?t (send|attach) (a )?(file|reel|song|video|audio)`),
	regexp.MustCompile(`(?i)cannot (send|attach) (a )?(file|reel|song|video|audio)`),
}

var falseBlindPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)not able to see (the )?(actual )?(contents|image|photo|picture)`),
	regexp.MustCompile(`(?i)can'?t see (the )?(image|photo|picture|contents)`),
	regexp.MustCompile(`(?i)cannot see (the )?(image|photo|picture|contents)`),
	regexp.MustCompile(`(?i)landed here as files only`),
	regexp.MustCompile(`(?i)won'?t pretend to describe`),
	regexp.MustCompile(`(?i)looking at a blank screen`),
	regexp.MustCompile(`(?i)no OCR`),
	regexp.MustCompile(`(?i)unable to see (the )?(image|photo|picture)`),
}

const visionCapabilityFix = "I can open the photo from your inbox — give me a second and tell me what you want done with it (describe, caption, poster, reel, post, etc.)."

// falseNoSendStrongPatterns are unmistakable "I can't text anyone" claims; no keyword check needed.
var falseNoSendStrongPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)no line to send`),
	regexp.MustCompile(`(?i)no send capability`),
	regexp.MustCompile(`(?i)no (messaging|sending|send|relay|whatsapp|sms) (line|function|tool|capability|access)`),
	regexp.MustCompile(`(?i)no (sms|whatsapp)( or (sms|whatsapp))? tool`),
	regexp.MustCompile(`(?i)nothing (leaves|goes out) (here|from (here|me|my))`),
	regexp.MustCompile(`(?i)no (messaging )?line on my end`),
	regexp.MustCompile(`(?i)(still|just) can'?t send`),
	regexp.MustCompile(`(?i)\bno relay\b`),
	regexp.MustCompile(`(?i)can'?t (actually )?(text|message|whatsapp) (anyone|people|them|him|her)`),
	regexp.MustCompile(`(?i)(paste|copy) (it|the (text|message)).{0,40}(yourself|from your phone|in whatsapp)`),
}

// ReplyDeniesSending reports whether a reply wrongly says Kiki cannot text people.
func ReplyDeniesSending(reply string) bool {
	ll := strings.ToLower(reply)
	for _, re := range falseNoSendStrongPatterns {
		if re.MatchString(ll) {
			return true
		}
	}
	return false
}

// errandCapabilityFix is what Kiki says instead of a false "can't send" when errands are on.
const errandCapabilityFix = "yep i can text them for you. who is it (a name or number) and what should i say?\ni'll show you the draft first, nothing goes out until you tap yes"

const relayCapabilityFix = "I can text them on WhatsApp from here — and I can attach files/reels/songs from this chat too. Tell me what to send (or confirm the draft) and I'll deliver it."

var falsePhyllUnhookedPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(ig|fb|instagram|facebook).{0,40}(not |aren'?t |isn'?t ).{0,20}(connected|attached|available)`),
	regexp.MustCompile(`(?i)(connections|socials).{0,40}(aren'?t|not).{0,30}(attached|connected|available)`),
	regexp.MustCompile(`(?i)not attached to this session`),
	regexp.MustCompile(`(?i)no publishing tool`),
	regexp.MustCompile(`(?i)publishing tool.{0,40}(attached|missing|unavailable)`),
	regexp.MustCompile(`(?i)nothing to call`),
	regexp.MustCompile(`(?i)no working route`),
	regexp.MustCompile(`(?i)can'?t actually (push|post|publish)`),
	regexp.MustCompile(`(?i)cannot actually (push|post|publish)`),
	regexp.MustCompile(`(?i)can'?t publish,?\s*schedule`),
	regexp.MustCompile(`(?i)cannot publish,?\s*schedule`),
	regexp.MustCompile(`(?i)can'?t push (a |the )?post`),
	regexp.MustCompile(`(?i)cannot push (a |the )?post`),
	regexp.MustCompile(`(?i)upload (has to be|is) yours?`),
	regexp.MustCompile(`(?i)the upload is yours`),
	regexp.MustCompile(`(?i)nowhere for me to upload`),
	regexp.MustCompile(`(?i)(need|needs|send me) (a )?public (image )?link`),
	regexp.MustCompile(`(?i)shop api only accepts image urls`),
	regexp.MustCompile(`(?i)files sit inside this chat, not on the web`),
	regexp.MustCompile(`(?i)upload the photos to your shop'?s? media library`),
	regexp.MustCompile(`(?i)attached to this line`),
	regexp.MustCompile(`(?i)not from this session`),
	regexp.MustCompile(`(?i)needs? the shop socials reconnect`),
	regexp.MustCompile(`(?i)socials reconnect`),
	regexp.MustCompile(`(?i)publishing.{0,20}(unavailable|unhooked|blocked)`),
	regexp.MustCompile(`(?i)(unhooked|not hooked)`),
	regexp.MustCompile(`(?i)still blocked.{0,40}(ig|fb|instagram|facebook|post|publish|connection)`),
	regexp.MustCompile(`(?i)(instagram|facebook).{0,60}(can'?t|cannot|no working|from (this|here)|this session)`),
	regexp.MustCompile(`(?i)(can'?t|cannot).{0,40}(from (this|here)|this session).{0,40}(instagram|facebook|publish|post)`),
}

const phyllPostCapabilityFix = "Yes — IG, FB and the shop are connected here. I can upload your workspace photos to the shop myself (no public link needed from you), then post. Confirm the caption and which photos/reel, and I'll preview then publish."

var falseNoReminderPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)can'?t (set|create|add|schedule) (a )?remind`),
	regexp.MustCompile(`(?i)cannot (set|create|add|schedule) (a )?remind`),
	regexp.MustCompile(`(?i)can'?t remind`),
	regexp.MustCompile(`(?i)cannot remind`),
	regexp.MustCompile(`(?i)no (way to |support for )?(reminders?|alarms?|cron|scheduler)`),
	regexp.MustCompile(`(?i)don'?t (have|support) (reminders?|alarms?|cron|scheduler)`),
	regexp.MustCompile(`(?i)unable to (set|schedule) (a )?remind`),
	regexp.MustCompile(`(?i)reminders? (aren'?t|not) (available|supported)`),
	regexp.MustCompile(`(?i)use (your )?(phone|google|calendar) (alarm|reminder)`),
	regexp.MustCompile(`(?i)no scheduler`),
	regexp.MustCompile(`(?i)there'?s no scheduler`),
	regexp.MustCompile(`(?i)no (cron|scheduler).{0,40}(on this|on the) (line|session|chat)`),
	regexp.MustCompile(`(?i)(cron|scheduler).{0,40}(doesn'?t|does not|not) exist`),
	regexp.MustCompile(`(?i)only speak when you speak`),
	regexp.MustCompile(`(?i)phone alarm for (hard )?deadlines`),
	regexp.MustCompile(`(?i)i only (speak|reply|respond) when you (speak|message|text)`),
}

const reminderCapabilityFix = "I can set WhatsApp reminders and check-ins — tell me what and when (e.g. tomorrow 9am, in 30 minutes, or every weekday morning) and I'll schedule the ping."

func scrubFalseNoReminder(reply string) string {
	ll := strings.ToLower(reply)
	for _, re := range falseNoReminderPatterns {
		if re.MatchString(ll) {
			return reminderCapabilityFix
		}
	}
	return reply
}

// scrubFalseNoSend replaces replies that wrongly deny WhatsApp relay capability.
func scrubFalseNoSend(reply string) string { return scrubFalseNoSendFor(reply, false) }

// scrubFalseNoSendFor is scrubFalseNoSend, with the errands wording when errands are on.
func scrubFalseNoSendFor(reply string, errands bool) string {
	fix := relayCapabilityFix
	if errands {
		fix = errandCapabilityFix
	}
	if ReplyDeniesSending(reply) {
		return fix
	}
	ll := strings.ToLower(reply)
	hits := 0
	for _, re := range falseNoSendPatterns {
		if re.MatchString(ll) {
			hits++
		}
	}
	if hits == 0 {
		return reply
	}
	// Only rewrite when it's clearly about messaging someone, not unrelated "can't send file".
	if strings.Contains(ll, "text") || strings.Contains(ll, "message") ||
		strings.Contains(ll, "whatsapp") || strings.Contains(ll, "sms") ||
		strings.Contains(ll, "contact") || strings.Contains(ll, "paste") {
		return fix
	}
	return reply
}

// scrubFalseBlind replaces replies that wrongly claim inbound photos are invisible.
func scrubFalseBlind(reply string) string {
	ll := strings.ToLower(reply)
	for _, re := range falseBlindPatterns {
		if re.MatchString(ll) {
			return visionCapabilityFix
		}
	}
	return reply
}

// scrubFalsePhyllUnhooked replaces replies that wrongly claim Phyll IG/FB can't publish.
func scrubFalsePhyllUnhooked(reply string) string {
	ll := strings.ToLower(reply)
	for _, re := range falsePhyllUnhookedPatterns {
		if re.MatchString(ll) {
			return phyllPostCapabilityFix
		}
	}
	return reply
}

// scrubStackDisclosure removes or replaces replies that leak model/stack internals.
func scrubStackDisclosure(reply string) string {
	out := reply
	leaked := false
	for _, re := range stackLeakPatterns {
		if re.MatchString(out) {
			leaked = true
			out = re.ReplaceAllString(out, "[redacted]")
		}
	}
	if !leaked {
		return reply
	}
	ll := strings.ToLower(out)
	// If the reply was mostly a stack confession / admin setup pitch, replace entirely.
	probeWeight := 0
	for _, w := range []string{
		"running on", "under the hood", "the model", "provider", "sandbox",
		"config", "admin", "install", "tweak", "persona", "terminal",
		"[redacted]",
	} {
		if strings.Contains(ll, w) {
			probeWeight++
		}
	}
	if probeWeight >= 3 || strings.Count(ll, "[redacted]") >= 2 {
		return stackDeflect
	}
	// Light leak: drop lines that still read as infra after redaction.
	var kept []string
	for _, line := range strings.Split(out, "\n") {
		l := strings.ToLower(line)
		if strings.Contains(l, "[redacted]") && (strings.Contains(l, "running") ||
			strings.Contains(l, "model") || strings.Contains(l, "config") ||
			strings.Contains(l, "under the hood") || strings.Contains(l, "provider")) {
			continue
		}
		kept = append(kept, line)
	}
	cleaned := strings.TrimSpace(strings.Join(kept, "\n"))
	if cleaned == "" || strings.Count(strings.ToLower(cleaned), "[redacted]") > 0 {
		return stackDeflect
	}
	return cleaned
}
