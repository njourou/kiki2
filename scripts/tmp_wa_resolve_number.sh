#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
# show cloud-related keys without secrets
python3 - <<'PY'
import os,re,json,urllib.request
keys=[k for k in os.environ if re.search(r'WA_CLOUD|PHONE_NUMBER|GRAPH', k, re.I)]
for k in sorted(keys):
    v=os.environ[k]
    if re.search(r'TOKEN|SECRET|KEY|PASSWORD', k, re.I):
        print(f"{k}=***len{len(v)}")
    else:
        print(f"{k}={v}")

token=os.environ.get('WA_CLOUD_TOKEN') or os.environ.get('KIKI2_WA_CLOUD_TOKEN') or ''
pids=[]
for k in ('WA_CLOUD_PHONE_NUMBER_ID','WA_CLOUD_PHONE_NUMBER_ID_2','KIKI2_WA_CLOUD_PHONE_NUMBER_ID','KIKI2_WA_CLOUD_PHONE_NUMBER_ID_2'):
    if os.environ.get(k):
        pids.append((k, os.environ[k]))
base=os.environ.get('WA_CLOUD_GRAPH_BASE') or os.environ.get('KIKI2_WA_CLOUD_GRAPH_BASE') or 'https://graph.facebook.com/v23.0'
print('graph_base', base)
print('token_set', bool(token), 'pids', pids)

def get(url):
    req=urllib.request.Request(url, headers={'Authorization': f'Bearer {token}'})
    with urllib.request.urlopen(req, timeout=20) as r:
        return json.load(r)

if token and pids:
    for name,pid in pids:
        try:
            data=get(f"{base.rstrip('/')}/{pid}?fields=display_phone_number,verified_name,quality_rating")
            print(name, pid, '=>', data)
            disp=re.sub(r'\D','', data.get('display_phone_number') or '')
            if disp:
                print('LINK', f'https://wa.me/{disp}')
        except Exception as e:
            print('fail', name, pid, e)

# baileys creds me id
import pathlib
p=pathlib.Path('/srv/kiki2/wa-auth/creds.json')
if p.exists():
    c=json.loads(p.read_text())
    me=c.get('me') or {}
    print('baileys_me', me)
    jid=me.get('id') or ''
    if jid:
        num=jid.split('@')[0].split(':')[0]
        print('baileys_num', num)
        if num.isdigit():
            print('BAILEYS_LINK', f'https://wa.me/{num}')
PY
curl -sS https://getkiki.co.ke/ 2>/dev/null | tr '"' '\n' | grep -iE 'wa.me|whatsapp|2547' | head -30
curl -sS https://kiki.co.ke/ 2>/dev/null | tr '"' '\n' | grep -iE 'wa.me|whatsapp|2547' | head -20
