package notification

import (
	"strings"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Instant Milega pushes: one table holds every push's words (English and Hindi) and how the phone
// should treat it. The booking code creates a notification with InstantRequest, which writes the
// English words for the in-app list and keeps the message key and its blanks in metadata ("msg",
// "msg_args"); the push service words the push again in the member's language (RenderInstant).
// Hirers read "booking", workers read "kaam"; nobody ever sees "gig".

// Action button sets the app registers (iOS notification categories, Android click_action)
const (
	ActionBookingLive = "BOOKING_LIVE" // Call worker, Track
	ActionOffer       = "OFFER"        // Accept, Decline
	ActionRateWorker  = "RATE_WORKER"  // Rate
)

// Which notification a push replaces on the phone
const (
	TagBooking = iota // one updating notification per booking (km-job-<id>, or km-group-<id>)
	TagOffer          // the ringing offer (km-offer-<job id>); a withdrawn offer replaces it
	TagOwn            // stands alone
)

// InstantPush is one push of the table
type InstantPush struct {
	Type string    // notification type the app and the website already know
	En   [2]string // title, body with {blanks}
	Hi   [2]string
	// Action is the button set (ActionBookingLive...), "" for none
	Action string
	// Screen is the app screen tapping opens: booking, booking_photos, rate, offer, kaam_feed,
	// wallet, pass, group, sos
	Screen string
	// TimeSensitive breaks through iOS Focus: offers, arrival and safety
	TimeSensitive bool
	// Image attaches the worker's photo (hirer's booking pushes)
	Image bool
	Tag   int
}

var instantPushes = map[string]InstantPush{
	// ---- Hirer: the booking ----
	"claimed_eta": {Type: "instant_job_claimed", Action: ActionBookingLive, Screen: "booking", Image: true,
		En: [2]string{"{name} is on the way", "Accepted your {skill} booking. About {eta} min away."},
		Hi: [2]string{"{name} आ रहे हैं", "आपकी {skill} बुकिंग स्वीकार कर ली है। लगभग {eta} मिनट में पहुँचेंगे।"}},
	"claimed": {Type: "instant_job_claimed", Action: ActionBookingLive, Screen: "booking", Image: true,
		En: [2]string{"{name} is on the way", "Accepted your {skill} booking at {address}."},
		Hi: [2]string{"{name} आ रहे हैं", "{address} पर आपकी {skill} बुकिंग स्वीकार कर ली है।"}},
	"arriving": {Type: "instant_job_arriving", Action: ActionBookingLive, Screen: "booking", Image: true, TimeSensitive: true,
		En: [2]string{"{name} is almost there", "Arriving in about 2 min for your {skill} booking. Keep the start code ready."},
		Hi: [2]string{"{name} बस पहुँचने वाले हैं", "आपकी {skill} बुकिंग के लिए लगभग 2 मिनट में पहुँचेंगे। स्टार्ट कोड तैयार रखें।"}},
	"arrived": {Type: "instant_job_arrived", Action: ActionBookingLive, Screen: "booking", Image: true, TimeSensitive: true,
		En: [2]string{"{name} has arrived", "{name} has arrived for your {skill} booking. Share the start code at the door."},
		Hi: [2]string{"{name} पहुँच गए हैं", "{name} आपकी {skill} बुकिंग के लिए पहुँच गए हैं। दरवाज़े पर स्टार्ट कोड बताएं।"}},
	"arrived_verified": {Type: "instant_job_arrived", Action: ActionBookingLive, Screen: "booking", Image: true, TimeSensitive: true,
		En: [2]string{"{name} has arrived", "{name} has arrived for your {skill} booking (location verified). Share the start code at the door."},
		Hi: [2]string{"{name} पहुँच गए हैं", "{name} आपकी {skill} बुकिंग के लिए पहुँच गए हैं (लोकेशन की पुष्टि हुई)। दरवाज़े पर स्टार्ट कोड बताएं।"}},
	"started": {Type: "instant_job_started", Action: ActionBookingLive, Screen: "booking", Image: true,
		En: [2]string{"Booking started", "{name} has started your {skill} booking. Billing has begun."},
		Hi: [2]string{"बुकिंग शुरू हुई", "{name} ने आपकी {skill} बुकिंग शुरू कर दी है। बिलिंग शुरू हो गई है।"}},
	"photos_one": {Type: "instant_job_photos_added", Screen: "booking_photos", Image: true,
		En: [2]string{"New photo of your booking", "{name} added a photo to your {skill} booking. Tap to see it."},
		Hi: [2]string{"आपकी बुकिंग की नई फ़ोटो", "{name} ने आपकी {skill} बुकिंग में एक फ़ोटो जोड़ी है। देखने के लिए टैप करें।"}},
	"photos_many": {Type: "instant_job_photos_added", Screen: "booking_photos", Image: true,
		En: [2]string{"New photos of your booking", "{name} added {count} photos to your {skill} booking. Tap to see them."},
		Hi: [2]string{"आपकी बुकिंग की नई फ़ोटो", "{name} ने आपकी {skill} बुकिंग में {count} फ़ोटो जोड़ी हैं। देखने के लिए टैप करें।"}},
	"finished_rate": {Type: "instant_job_finished", Action: ActionRateWorker, Screen: "rate", Image: true,
		En: [2]string{"Booking finished, rate {name}", "Your {skill} booking is done and {amount} is paid. How was {name}?"},
		Hi: [2]string{"बुकिंग पूरी हुई, {name} को रेटिंग दें", "आपकी {skill} बुकिंग पूरी हुई और {amount} का भुगतान हो गया। {name} का काम कैसा रहा?"}},
	"cash_due_hirer": {Type: "instant_job_cash_due", Action: ActionRateWorker, Screen: "rate", Image: true,
		En: [2]string{"Booking finished, pay in cash", "Your {skill} booking is done. Pay {amount} in cash to {name}, then rate them."},
		Hi: [2]string{"बुकिंग पूरी हुई, नकद भुगतान करें", "आपकी {skill} बुकिंग पूरी हुई। {name} को {amount} नकद दें, फिर उन्हें रेटिंग दें।"}},
	"payment_due": {Type: "instant_job_payment_due", Screen: "booking",
		En: [2]string{"Payment due for your booking", "Your {skill} booking is finished. Add {amount} to your wallet and pay the worker."},
		Hi: [2]string{"आपकी बुकिंग का भुगतान बाकी है", "आपकी {skill} बुकिंग पूरी हुई। वॉलेट में {amount} जोड़ें और वर्कर को भुगतान करें।"}},
	"cash_not_paid": {Type: "instant_job_cash_not_paid", Screen: "booking",
		En: [2]string{"Cash payment not received", "The worker says they haven't received {amount} in cash for your {skill} booking. Please pay them. If you already have, contact support from Help."},
		Hi: [2]string{"नकद भुगतान नहीं मिला", "वर्कर का कहना है कि आपकी {skill} बुकिंग के {amount} नकद उन्हें नहीं मिले। कृपया भुगतान करें। अगर कर चुके हैं, तो Help में जाकर सपोर्ट से बात करें।"}},
	"still_running_hirer": {Type: "instant_job_still_running", Screen: "booking",
		En: [2]string{"Is the work finished?", "Your {skill} booking is still running and being billed. Finish it in the app if the work is done."},
		Hi: [2]string{"क्या काम पूरा हो गया?", "आपकी {skill} बुकिंग अभी चल रही है और बिल बन रहा है। काम हो गया हो तो ऐप में बुकिंग खत्म करें।"}},
	"auto_ended": {Type: "instant_job_auto_ended", Screen: "booking",
		En: [2]string{"We ended your booking", "Your {skill} booking was still running, so we ended it. You're billed {amount}, up to the time we reminded you. If this is wrong, contact support from Help."},
		Hi: [2]string{"हमने आपकी बुकिंग खत्म कर दी", "आपकी {skill} बुकिंग अभी भी चल रही थी, इसलिए हमने इसे खत्म कर दिया। रिमाइंडर के समय तक का बिल {amount} है। कुछ गलत लगे तो Help में जाकर सपोर्ट से बात करें।"}},
	"worker_cancelled": {Type: "instant_job_worker_cancelled", Screen: "booking",
		En: [2]string{"Finding you another worker", "The worker can't come for your {skill} booking. We're finding you another worker."},
		Hi: [2]string{"आपके लिए दूसरा वर्कर ढूँढ रहे हैं", "वर्कर आपकी {skill} बुकिंग के लिए नहीं आ पाएंगे। हम आपके लिए दूसरा वर्कर ढूँढ रहे हैं।"}},
	"no_show_hirer": {Type: "instant_job_no_show", Screen: "booking",
		En: [2]string{"Worker didn't come", "The worker didn't arrive for your {skill} booking, so we cancelled it. You pay nothing. Book again to find another worker."},
		Hi: [2]string{"वर्कर नहीं आए", "वर्कर आपकी {skill} बुकिंग के लिए नहीं पहुँचे, इसलिए हमने इसे रद्द कर दिया। आपको कुछ नहीं देना है। दूसरा वर्कर पाने के लिए फिर से बुक करें।"}},
	"expired": {Type: "instant_job_expired", Screen: "booking",
		En: [2]string{"No worker found", "Nobody was free for your {skill} booking. Book again to try now."},
		Hi: [2]string{"कोई वर्कर नहीं मिला", "आपकी {skill} बुकिंग के लिए कोई वर्कर खाली नहीं था। अभी फिर से बुक करके देखें।"}},
	"expired_scheduled": {Type: "instant_job_expired", Screen: "booking",
		En: [2]string{"No worker found", "Nobody was free for your {skill} booking at {time}. Book again to try now."},
		Hi: [2]string{"कोई वर्कर नहीं मिला", "{time} की आपकी {skill} बुकिंग के लिए कोई वर्कर खाली नहीं था। अभी फिर से बुक करके देखें।"}},
	"search_started": {Type: "instant_job_search_started", Screen: "booking",
		En: [2]string{"Finding your worker", "We're finding a worker for your {skill} booking at {time}."},
		Hi: [2]string{"आपका वर्कर ढूँढ रहे हैं", "{time} की आपकी {skill} बुकिंग के लिए हम वर्कर ढूँढ रहे हैं।"}},
	"search_started_group": {Type: "instant_job_search_started", Screen: "group",
		En: [2]string{"Finding your workers", "We're finding workers for your {skill} booking at {time}."},
		Hi: [2]string{"आपके वर्कर ढूँढ रहे हैं", "{time} की आपकी {skill} बुकिंग के लिए हम वर्कर ढूँढ रहे हैं।"}},
	"group_partial": {Type: "instant_group_search_ended", Screen: "group",
		En: [2]string{"{found} of {wanted} workers found", "{found} of {wanted} workers are coming for your {skill} booking. We couldn't find the rest in time."},
		Hi: [2]string{"{wanted} में से {found} वर्कर मिले", "आपकी {skill} बुकिंग के लिए {wanted} में से {found} वर्कर आ रहे हैं। बाकी वर्कर समय पर नहीं मिल पाए।"}},
	"group_none": {Type: "instant_group_search_ended", Screen: "group",
		En: [2]string{"No worker found", "Nobody was free for your {skill} booking. Book again to try now."},
		Hi: [2]string{"कोई वर्कर नहीं मिला", "आपकी {skill} बुकिंग के लिए कोई वर्कर खाली नहीं था। अभी फिर से बुक करके देखें।"}},

	// ---- Either side: safety ----
	"sos_received": {Type: "instant_job_sos_received", Screen: "sos", TimeSensitive: true, Tag: TagOwn,
		En: [2]string{"SOS received", "Support has been alerted and will call you. If you are in danger, call 112 now."},
		Hi: [2]string{"SOS मिल गया", "सपोर्ट टीम को सूचना दे दी गई है, वे आपको कॉल करेंगे। खतरे में हों तो अभी 112 पर कॉल करें।"}},

	// ---- Worker: the kaam ----
	"offer": {Type: "instant_job_offer", Action: ActionOffer, Screen: "offer", TimeSensitive: true, Tag: TagOffer,
		En: [2]string{"New kaam for you", "{skill}, {km} km away, {rate} an hour. Accept within 60 seconds."},
		Hi: [2]string{"आपके लिए नया काम", "{skill}, {km} किमी दूर, {rate} प्रति घंटा। 60 सेकंड में स्वीकार करें।"}},
	"offer_again": {Type: "instant_job_offer", Action: ActionOffer, Screen: "offer", TimeSensitive: true, Tag: TagOffer,
		En: [2]string{"Your customer wants you again", "{skill}, {km} km away, {rate} an hour. Accept within 60 seconds."},
		Hi: [2]string{"आपके ग्राहक आपको फिर से बुला रहे हैं", "{skill}, {km} किमी दूर, {rate} प्रति घंटा। 60 सेकंड में स्वीकार करें।"}},
	"offer_withdrawn": {Type: "instant_job_cancelled", Screen: "kaam_feed", Tag: TagOffer,
		En: [2]string{"Kaam cancelled", "The customer cancelled this {skill} kaam before it was accepted."},
		Hi: [2]string{"काम रद्द हुआ", "स्वीकार होने से पहले ही ग्राहक ने यह {skill} काम रद्द कर दिया।"}},
	"job_nearby": {Type: "instant_job_nearby", Screen: "kaam_feed", Tag: TagOwn,
		En: [2]string{"New kaam near you", "{skill}, {km} km away, {rate} an hour. Accept it before someone else does."},
		Hi: [2]string{"आपके पास नया काम", "{skill}, {km} किमी दूर, {rate} प्रति घंटा। कोई और ले, उससे पहले स्वीकार करें।"}},
	"cancelled_by_hirer": {Type: "instant_job_cancelled", Screen: "booking",
		En: [2]string{"Kaam cancelled", "The customer cancelled the {skill} kaam."},
		Hi: [2]string{"काम रद्द हुआ", "ग्राहक ने {skill} का काम रद्द कर दिया।"}},
	"cancelled_by_hirer_credit": {Type: "instant_job_cancelled", Screen: "booking",
		En: [2]string{"Kaam cancelled", "The customer cancelled the {skill} kaam. Your pass credit is back."},
		Hi: [2]string{"काम रद्द हुआ", "ग्राहक ने {skill} का काम रद्द कर दिया। आपका पास क्रेडिट वापस मिल गया है।"}},
	"cancelled_by_hirer_fee": {Type: "instant_job_cancelled", Screen: "booking",
		En: [2]string{"Kaam cancelled", "The customer cancelled the {skill} kaam. {amount} is in your wallet earnings."},
		Hi: [2]string{"काम रद्द हुआ", "ग्राहक ने {skill} का काम रद्द कर दिया। {amount} आपकी वॉलेट कमाई में जुड़ गए हैं।"}},
	"cancelled_by_hirer_fee_credit": {Type: "instant_job_cancelled", Screen: "booking",
		En: [2]string{"Kaam cancelled", "The customer cancelled the {skill} kaam. {amount} is in your wallet earnings. Your pass credit is back."},
		Hi: [2]string{"काम रद्द हुआ", "ग्राहक ने {skill} का काम रद्द कर दिया। {amount} आपकी वॉलेट कमाई में जुड़ गए हैं। आपका पास क्रेडिट वापस मिल गया है।"}},
	"cancelled_late_by_hirer": {Type: "instant_job_cancelled", Screen: "booking",
		En: [2]string{"Kaam cancelled", "The customer cancelled the {skill} kaam because you didn't arrive in time."},
		Hi: [2]string{"काम रद्द हुआ", "आप समय पर नहीं पहुँचे, इसलिए ग्राहक ने {skill} का काम रद्द कर दिया।"}},
	"cancelled_late": {Type: "instant_job_cancelled", Screen: "booking",
		En: [2]string{"Kaam cancelled", "The {skill} kaam was cancelled because you didn't arrive in time."},
		Hi: [2]string{"काम रद्द हुआ", "आप समय पर नहीं पहुँचे, इसलिए {skill} का काम रद्द हो गया।"}},
	"still_running_worker": {Type: "instant_job_still_running", Screen: "booking",
		En: [2]string{"Is the kaam finished?", "Your {skill} kaam is still running. Enter the end code if the work is done, or it ends on its own in an hour."},
		Hi: [2]string{"क्या काम पूरा हो गया?", "आपका {skill} काम अभी चल रहा है। काम हो गया हो तो एंड कोड डालें, वरना यह एक घंटे में अपने-आप खत्म हो जाएगा।"}},
	"paid": {Type: "instant_job_paid", Screen: "wallet",
		En: [2]string{"Kaam finished, you've been paid", "{amount} for your {skill} kaam is in your wallet earnings."},
		Hi: [2]string{"काम पूरा हुआ, पैसे मिल गए", "आपके {skill} काम के {amount} आपकी वॉलेट कमाई में जुड़ गए हैं।"}},
	"cash_due_worker": {Type: "instant_job_cash_due", Screen: "booking",
		En: [2]string{"Kaam finished, collect cash", "Collect {amount} in cash from the customer for your {skill} kaam."},
		Hi: [2]string{"काम पूरा हुआ, नकद लें", "अपने {skill} काम के लिए ग्राहक से {amount} नकद लें।"}},
	"pass_activated": {Type: "instant_pass_activated", Screen: "pass", Tag: TagOwn,
		En: [2]string{"InstantPass activated", "Your InstantPass is active: 10 kaam credits and unlimited chats for 90 days."},
		Hi: [2]string{"InstantPass चालू हो गया", "आपका InstantPass चालू है: 90 दिनों के लिए 10 काम क्रेडिट और अनलिमिटेड चैट।"}},
	"pass_refunded_bank": {Type: "instant_pass_refunded", Screen: "wallet", Tag: TagOwn,
		En: [2]string{"InstantPass refunded", "Your InstantPass is cancelled. {amount} will reach your bank account or UPI in 5-7 working days."},
		Hi: [2]string{"InstantPass का रिफ़ंड", "आपका InstantPass रद्द हो गया है। {amount} 5-7 कामकाजी दिनों में आपके बैंक खाते या UPI में आ जाएंगे।"}},
	"pass_refunded_wallet": {Type: "instant_pass_refunded", Screen: "wallet", Tag: TagOwn,
		En: [2]string{"InstantPass refunded", "Your InstantPass is cancelled and {amount} is back in your wallet."},
		Hi: [2]string{"InstantPass का रिफ़ंड", "आपका InstantPass रद्द हो गया है और {amount} आपके वॉलेट में वापस आ गए हैं।"}},
}

// LookupInstant returns the table entry for a message key
func LookupInstant(key string) (InstantPush, bool) {
	p, ok := instantPushes[key]
	return p, ok
}

// RenderInstant words the push for key in lang ("hi" has Hindi; every other language gets English)
func RenderInstant(key, lang string, args map[string]string) (title, body string, ok bool) {
	p, ok := instantPushes[key]
	if !ok {
		return "", "", false
	}
	text := p.En
	if lang == "hi" {
		text = p.Hi
	}
	return fill(text[0], args), fill(text[1], args), true
}

func fill(s string, args map[string]string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	pairs := make([]string, 0, len(args)*2)
	for k, v := range args {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

// InstantRequest fills req with the push's type and English words (for the in-app list), and keeps
// the key and blanks so the push can be worded in the member's own language. Unknown keys leave req
// as it is.
func InstantRequest(key string, args map[string]string, req CreateNotificationRequest) CreateNotificationRequest {
	p, ok := instantPushes[key]
	if !ok {
		return req
	}
	req.Type = p.Type
	if req.Category == "" {
		req.Category = CategoryJobs
	}
	req.Title, req.Message, _ = RenderInstant(key, "en", args)
	meta := make(map[string]interface{}, len(req.Metadata)+2)
	for k, v := range req.Metadata {
		meta[k] = v
	}
	meta["msg"] = key
	if len(args) > 0 {
		meta["msg_args"] = args
	}
	req.Metadata = meta
	return req
}

// InstantArgs reads msg_args back from a notification's metadata (in memory it is a
// map[string]string; read back from MongoDB it is a document)
func InstantArgs(meta map[string]interface{}) map[string]string {
	switch a := meta["msg_args"].(type) {
	case map[string]string:
		return a
	case map[string]interface{}:
		return stringValues(a)
	case primitive.M:
		return stringValues(a)
	}
	return nil
}

func stringValues(a map[string]interface{}) map[string]string {
	out := make(map[string]string, len(a))
	for k, v := range a {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}
