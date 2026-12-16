package job

import "testing"

func TestScrubStackDisclosureHermesDeepSeek(t *testing.T) {
	in := "Yep — I'm running on Hermes Agent, Nous Research's kit. Under the hood the model's DeepSeek Flash right now."
	out := scrubStackDisclosure(in)
	if out != stackDeflect {
		t.Fatalf("got %q", out)
	}
}

func TestScrubStackDisclosureLeavesNormal(t *testing.T) {
	in := "Sawa — I'll draft that caption for the duvet set."
	if scrubStackDisclosure(in) != in {
		t.Fatalf("changed normal reply")
	}
}

func TestScrubFalseNoSend(t *testing.T) {
	in := "Can't send it — no messaging line here, remember. But here's the text, ready to paste:\n\nHey"
	out := scrubFalseNoSend(in)
	if out != relayCapabilityFix {
		t.Fatalf("got %q", out)
	}
	ok := "Draft preview: Hey — confirm and I'll relay_send."
	if scrubFalseNoSend(ok) != ok {
		t.Fatalf("changed normal relay reply")
	}
}

func TestScrubFalsePhyllUnhooked(t *testing.T) {
	in := "Still blocked — the IG/FB publishing connections aren't attached to this session, so I can't push the post."
	out := scrubFalsePhyllUnhooked(in)
	if out != phyllPostCapabilityFix {
		t.Fatalf("got %q", out)
	}
	in2 := "The accounts are linked on the shop side, but this session has no publishing tool attached, so I can't actually push a post from here; the upload has to be you until the connection is attached to this line again."
	if scrubFalsePhyllUnhooked(in2) != phyllPostCapabilityFix {
		t.Fatalf("missed new unhooked phrasing")
	}
	in3 := "No. Not from this session — I have no working route to Instagram or Facebook, so I can't publish, schedule or DM from here.\n\nI can make the files and copy; the upload is yours."
	if scrubFalsePhyllUnhooked(in3) != phyllPostCapabilityFix {
		t.Fatalf("missed route/upload-is-yours phrasing")
	}
	ok := "IG and FB are connected — I'll preview then publish when you confirm."
	if scrubFalsePhyllUnhooked(ok) != ok {
		t.Fatalf("changed normal phyll reply")
	}
}
