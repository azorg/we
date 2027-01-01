#!/usr/bin/env python3
"""One bounded matched block; no credential files or credential-bearing subprocess environment."""
import argparse
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import tempfile
import time
from datetime import datetime, timezone
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[3]
OUT_BASE = REPO / 'dist/rs-0070/live'
TASK_FILE = HERE / 'tasks.json'
PREVIEW_CONFIG = {'model': 'preview', 'base_url': 'http://127.0.0.1:1/v1'}
REV = '4512bd5827ddc3cf5e2d92123664dbbaa0ad9ffd'
SYSTEM = 'You are a read-only code navigation assistant. Inspect the source using available tools. Do not delegate or edit. For grep, scope to a directory, not a single file; then use read for a targeted source range.'
GUIDE = 'For declarations and structure, start with idx (sym for a known name and file for a known path); use grep first for exact literals and regexes. Verify evidence with read; if idx misses, use grep.'
FORMAT = 'Return JSON only: {"name":"identifier","citations":[{"path":"repository-relative path","start":1,"end":1}]}. Use one citation per requested location, in the order asked. For a single line set start and end to that line.'
SCOPE = {
 'we-go': ['go.mod','pkg/markdown/math.go','pkg/markdown/wrap.go','pkg/textwidth/wrap.go','internal/tui/mermaid.go'],
 'we-lua': ['extensions/beep/main.lua','extensions/prompt-rules/main.lua','extensions/index-lua/store.lua'],
 'linux-c-slice': ['init/main.c','include/linux/start_kernel.h','kernel/sched/core.c'],
 'linux-rust-slice': ['samples/rust/rust_minimal.rs','samples/rust/rust_driver_faux.rs','rust/kernel/time.rs'],
}
TASKS = json.loads(TASK_FILE.read_text())
USAGE = ('input_tokens','output_tokens','total_tokens','request_bytes','response_bytes')
TOOLS = {'read','grep','find','ls','idx','agent'}


def sha(data):
    return hashlib.sha256(data).hexdigest()


def save(path, obj):
    path.write_text(json.dumps(obj, indent=2, ensure_ascii=True)+'\n')


def run(args, wd, env, timeout=30):
    tick = time.monotonic()
    try:
        proc = subprocess.run(args,cwd=wd,env=env,stdin=subprocess.DEVNULL,capture_output=True,timeout=timeout)
        rc, out, err = proc.returncode, proc.stdout, proc.stderr
    except subprocess.TimeoutExpired as ex:
        rc,out,err = 124,ex.stdout or b'',ex.stderr or b''
    info = dict(rc=rc,wall_ms=round(1000*(time.monotonic()-tick),3),out_bytes=len(out),stderr_bytes=len(err))
    return info, out.decode(errors='replace'), err.decode(errors='replace')


def measure(args, wd, env):
    info, out, _ = run(args, wd, env)
    return info, out


def opted_in_config(path):
    # Only read the explicitly supplied anonymous endpoint config, never the user profile.
    if os.environ.get('WE_OFFLINE', '').lower() not in ('', '0', 'false'):
        raise ValueError('offline policy enabled')
    if os.environ.get('WE_MANAGED_POLICY') or Path('/etc/we/policy.yaml').exists():
        raise ValueError('managed policy present')
    if path.is_symlink() or not path.is_file() or path.stat().st_size > 4096:
        raise ValueError('expected a small regular config file')
    config = json.loads(path.read_text())
    if not isinstance(config, dict) or set(config) != {'model', 'base_url'}:
        raise ValueError('expected only model and base_url')
    if not all(isinstance(value, str) for value in config.values()):
        raise ValueError('expected string values')
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._/-]{0,127}', config['model']):
        raise ValueError('invalid model identifier')
    url = urlsplit(config['base_url'])
    if (url.scheme not in ('http', 'https') or not url.hostname or url.username is not None
            or url.password is not None or url.path not in ('', '/', '/v1', '/v1/')
            or not re.fullmatch(r'https?://(?:[A-Za-z0-9._-]+|\[[0-9A-Fa-f:.]+\])(?::[0-9]+)?(?:/v1)?/?',
                                config['base_url'])):
        raise ValueError('expected a credential-free HTTP(S) API base URL')
    port = url.port or (443 if url.scheme == 'https' else 80)
    ips = {x[4][0] for x in socket.getaddrinfo(url.hostname, port, type=socket.SOCK_STREAM)}
    if not ips or any(not ipaddress.ip_address(ip).is_private for ip in ips):
        raise ValueError('expected a private endpoint')
    return config


def model_projection(config):
    return {'default-model': 'rs0070/' + config['model'], 'providers': {'rs0070': {
        'api': 'openai-completions', 'base-url': config['base_url'],
        'models': {config['model']: {'tools': True, 'max-tokens': 1024}}}}}


def answer_grade(answer,task):
    s = answer.strip()
    if s.startswith('```') and s.endswith('```') and '\n' in s:
        s = s.split('\n',1)[1][:-3].strip()
    try:
        a = json.loads(s)
    except ValueError:
        return None
    expected = [dict(path=p,start=x,end=y) for p,x,y,_ in task['checks']]
    return a == dict(name=task['symbol'],citations=expected)


def main(root, args, out_dir, config):
    linux = args.tree.resolve(strict=True)
    binary = args.bin.resolve(strict=True)
    makefile = linux / 'Makefile'
    if makefile.resolve(strict=True) != makefile:
        raise ValueError('unexpected Linux Makefile')
    version = dict(re.findall(r'^(VERSION|PATCHLEVEL|SUBLEVEL)\s*=\s*(\d+)', makefile.read_text(), re.M))
    if version != {'VERSION': '7', 'PATCHLEVEL': '3', 'SUBLEVEL': '11'}:
        raise ValueError('unexpected Linux release')
    newhome = root / 'home'
    newhome.mkdir()
    env0 = dict(PATH=os.defpath, HOME=str(newhome), LC_ALL='C', TZ='UTC',
                XDG_CONFIG_HOME=str(newhome/'config'), XDG_DATA_HOME=str(newhome/'data'),
                XDG_CACHE_HOME=str(newhome/'cache'), XDG_STATE_HOME=str(newhome/'state'))
    fixtures, hashes, providers = {}, {}, {}
    for label,files in SCOPE.items():
        ws = fixtures[label] = root/label
        for rel in files:
            f = ws/rel
            f.parent.mkdir(parents=True,exist_ok=True)
            if label.startswith('we-'):
                data = subprocess.check_output(['git','show',f'{REV}:{rel}'],cwd=REPO, env=env0, stderr=subprocess.DEVNULL)
            else:
                source = linux/rel
                if source.resolve(strict=True) != source or not source.is_file():
                    raise ValueError('invalid Linux source file')
                data = source.read_bytes()
            if b'\0' in data:
                raise ValueError('binary fixture')
            f.write_bytes(data)
            hashes[f'{label}/{rel}'] = dict(sha256=sha(data),bytes=len(data),lines=len(data.splitlines()))
    for task in TASKS:
        for rel,x,y,anchor in task['checks']:
            source = (fixtures[task['corpus']]/rel).read_text().splitlines()
            if not (0 < x <= y <= len(source) and anchor in source[x-1]
                    and (x == y or source[y-1].strip() == '}')):
                raise ValueError('fixture anchor mismatch')
    for task in TASKS:
        name = 'index-'+task['provider']
        providers[name] = {rel:subprocess.check_output(['git','show',f'{REV}:extensions/{name}/{rel}'],cwd=REPO, env=env0, stderr=subprocess.DEVNULL)
                           for rel in ('manifest.yaml','main.lua','store.lua')}
    binary_meta = subprocess.check_output([str(binary),'--version'], cwd=root, env=env0,
                                          stderr=subprocess.DEVNULL, text=True).strip()
    if not re.fullmatch(r'we [0-9.]+\+4512bd5(?: \(build [0-9TZ:+-]+\))?', binary_meta):
        raise ValueError('expected we built at the pinned revision')
    save(out_dir/'oracle.json',dict(frozen_utc=datetime.now(timezone.utc).isoformat(),revision=REV,
         tasks_sha256=sha(TASK_FILE.read_bytes()),harness_sha256=sha(Path(__file__).read_bytes()),
         fixture=hashes,providers={n:{p:sha(v) for p,v in f.items()} for n,f in providers.items()},
         format=FORMAT,system=SYSTEM,guidance=GUIDE,schedule=[[t['id'],t['order']] for t in TASKS],
         linux_label='copied Linux 7.3.11 source slices; not full Linux or archive validation',
         mode='live' if args.live else 'offline',binary=binary_meta,binary_sha256=sha(binary.read_bytes()),wall_limit_s=65,
         strict_grade='exact JSON data, optionally fenced; null means invalid JSON/no answer; no semantic adjudication',
         study='one descriptive block; no warmup traffic or harness retries'))
    blocked = None if args.live else 'Offline: live execution not requested'
    previews = {}
    controls = []
    rows = []
    preflight_ok = True
    for task in TASKS:
        tid = task['id']
        ws = fixtures[task['corpus']]
        agent_a,agent_i,warm = (root/f'{tid}-{x}' for x in ('A','index','warm'))
        for agentdir in (agent_a,agent_i):
            agentdir.mkdir()
            (agentdir/'permissions.yaml').write_text('rules:\n  - tool: agent\n    resource: "*"\n    effect: deny\n')
            save(agentdir/'models.yaml', model_projection(config))
        name = 'index-'+task['provider']
        dest = agent_i/'ext'/name
        dest.mkdir(parents=True)
        for f,data in providers[name].items():
            (dest/f).write_bytes(data)
        store = root/f'{tid}-store'
        envs = {v:dict(env0,WE_AGENT_DIR=str(agent_a if v=='A' else agent_i),
                     WEIDX_STORE_DIR=str(root/f'{tid}-A-unused' if v=='A' else store),WEIDX_QUOTA_MB='128',
                     **({} if args.live else {'WE_OFFLINE': '1'})) for v in 'ABC'}
        dry = dict(envs['B'], WE_OFFLINE='1')
        after,out = measure([str(binary),'idx','build','--json'],ws,dry)
        build = json.loads(out) if after['rc']==0 else {}
        built = bool(build) and not build.get('partial') and any(p.get('id')==task['provider'] and p.get('files',0)>0 for p in build.get('providers',[]))
        symbol = task['symbol']
        expected = task['checks'][0][:3]
        p,x,y = expected
        expected_idx = [p,x,y]
        if tid=='c':
            expected_idx[2] = 9244
        if tid=='go':
            expected_idx[2] = 244
        if tid=='lua':
            expected_idx[2] = 241
        g,glines = measure(['grep','-nHE','--',r'\b'+re.escape(symbol)+r'\(',*[f for f in SCOPE[task['corpus']] if f!='go.mod']],ws,dry)
        gkeys = {tuple(l.split(':',2)[:2]) for l in glines.splitlines()}
        control_ok = g['rc']==0 and all((path,str(start)) in gkeys for path,start,_,_ in task['checks'])
        read_pass = []
        for path,start,end,anchor in task['checks']:
            r, text = measure(['sed','-n',f'{max(1,start-1)},{end+1}p','--',path],ws,dry)
            read_pass.append(r['rc']==0 and anchor in text)
        i,idxout = measure([str(binary),'idx','sym','--json','--provider',task['provider'],symbol],ws,dry)
        idxdata = json.loads(idxout) if i['rc']==0 else {}
        idx_pass = not idxdata.get('partial') and any([r.get('path'),r.get('start'),r.get('end')]==expected_idx for r in idxdata.get('records',[]))
        fresh,_ = measure([str(binary),'idx','check','--json'],ws,dry)
        if store.exists():
            store.rename(warm)
        controls.append(dict(task=tid,build=after,idx=i,idx_expected=expected_idx,idx_pass=idx_pass,grep=g,grep_pass=control_ok,read_pass=read_pass,check=fresh))
        save(out_dir/'controls.json',controls)
        task_ready = built and idx_pass and control_ok and all(read_pass) and fresh['rc']==0
        ref = {}
        pp = {}
        for arm in 'ABC':
            expected_tools = {'read','grep','find','ls','agent'}|({'idx'} if arm!='A' else set())
            cmd = [str(binary),'run','--mode','json','--no-session','--no-mcp','--no-context-files',
                   '--no-skills','--no-prompt-templates','--no-themes','--no-approve','--thinking','off','--max-steps','8',
                   '--max-tokens','1024','--permission-mode','read-all','--redaction-policy','mask',
                   '--tools','read,grep,find,ls'+(',idx' if arm!='A' else ''),'--system-prompt',SYSTEM+('\n'+GUIDE if arm=='C' else '')]
            prompt = task['prompt']+'\n\n'+FORMAT
            ref[arm]=(cmd,prompt)
            info, output=measure(cmd+['--offline','--preview-request',prompt],ws,envs[arm])
            req=json.loads(output) if info['rc']==0 else {}
            names=sorted(t.get('name') or (t.get('function') or {}).get('name') for t in req.get('tools',[]))
            pp[arm] = (req,dict(info,tools=sorted(set(names) & TOOLS),tools_pass=set(names)==expected_tools,hint_pass=(GUIDE in output)==(arm=='C')))
        a,b,c = (pp[v][0] for v in 'ABC')
        hintless = json.loads(json.dumps(c).replace('\\n'+GUIDE,''))
        matched = {k:v for k,v in a.items() if k!='tools'}=={k:v for k,v in b.items() if k!='tools'} and b==hintless
        previews[tid] = dict(arms={k:v[1] for k,v in pp.items()},matched=matched)
        save(out_dir/'preview.json',previews)
        task_ready &= matched and all(x['tools_pass'] and x['hint_pass'] for _,x in pp.values())
        preflight_ok &= task_ready
        for arm in task['order']:
            row = dict(task=tid,arm=arm,strict_correct=None,rc=None,wall_ms=None,
                       **{k:None for k in USAGE})
            if blocked or not task_ready:
                row.update(status='not_run',reason='Technical preflight failed; see controls/preview' if not task_ready else blocked)
            else:
                if arm!='A':
                    if store.exists():
                        shutil.rmtree(store)
                    shutil.copytree(warm,store)
                cmd,prompt=ref[arm]
                save(out_dir/'current.json',dict(task=tid,arm=arm,started=datetime.now(timezone.utc).isoformat(),timeout_s=65))
                result,out,err=run(cmd+[prompt],ws,envs[arm],timeout=65)
                calls=[]; traces=[]; usage={}; answer=''; thinking=False
                for line in out.splitlines():
                    try:
                        event=json.loads(line)
                    except ValueError:
                        continue
                    if not isinstance(event, dict):
                        continue
                    k=event.get('type')
                    if event.get('kind')=='thinking' or k=='thinking':
                        thinking=True
                        continue
                    tool = event.get('tool')
                    tool = tool if isinstance(tool, str) and tool in TOOLS else 'other'
                    if k=='tool_call': calls.append(tool)
                    if k=='tool_result':
                        traces.append(dict(tool=tool,ms=numeric(event.get('duration_ms')),error=event.get('is_error') is True,bytes=len(str(event.get('output','')).encode()),flags=[w for w in ('partial','truncated','no matches') if w in str(event.get('output','')).lower()]))
                    if k=='usage': usage=event
                    if k=='done':
                        answer = event.get('text', '')
                        if not isinstance(answer, str):
                            answer = ''
                row.update(result,status='finished' if result['rc']==0 else ('timeout' if result['rc']==124 else 'error'),
                           calls=calls,trace=traces,thinking=thinking,
                           strict_correct=answer_grade(answer,task) if result['rc']==0 else False)
                row.update({k:numeric(usage.get(k)) for k in USAGE})
                if not calls and not answer and result['rc'] not in (0,124) and re.search(r'(?i)connection refused|unauthorized|HTTP (401|403|404|503)|missing API key|no route|offline mode blocks',err):
                    blocked = 'Endpoint request failed before tools or answer'
                if 'agent' in calls:
                    blocked = 'Model attempted forbidden delegation; stopped remaining live cells'
            rows.append(row)
            (out_dir/'runs.jsonl').write_text(''.join(json.dumps(r,ensure_ascii=True)+'\n' for r in rows))
            print(tid,arm,row['status'],row['wall_ms'],row['strict_correct'],row.get('calls'),flush=True)
    save(out_dir/'finished.json',dict(scheduled=len(rows),attempted=sum(r['rc'] is not None for r in rows),blocked=blocked))
    return int(not preflight_ok or (args.live and any(r['status'] != 'finished' for r in rows)))


def numeric(value):
    return value if type(value) in (int, float) else None


def cli():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--tree', type=Path, default=Path.home()/'work/linux/linux-7.3.11')
    ap.add_argument('--bin', type=Path, default=REPO/'bin/we')
    ap.add_argument('--out', type=Path, default=OUT_BASE/'replay')
    ap.add_argument('--live', action='store_true', help='opt in to sending fixture prompts and source')
    ap.add_argument('--endpoint-config', type=Path, help='local anonymous endpoint JSON file; not a URL or token')
    args = ap.parse_args()
    if args.live != (args.endpoint_config is not None):
        ap.error('--live and --endpoint-config must be used together')
    config = PREVIEW_CONFIG
    if args.live:
        try:
            config = opted_in_config(args.endpoint_config)
        except (ValueError, OSError):
            ap.error('anonymous endpoint config rejected or network use blocked; see README')
    target = args.out.resolve()
    if OUT_BASE.resolve() not in target.parents or target.is_relative_to(args.tree.resolve()):
        ap.error('output must be under dist/rs-0070/live and outside the Linux tree')
    os.umask(0o077)
    try:
        target.parent.mkdir(parents=True, exist_ok=True)
        target.mkdir(mode=0o700)
    except OSError:
        ap.error('cannot create output; use a new directory')
    try:
        with tempfile.TemporaryDirectory(prefix='rs0070-live-') as tmp:
            return main(Path(tmp), args, target, config)
    except (AssertionError, ValueError, OSError, subprocess.SubprocessError, TypeError, KeyError):
        ap.exit(2, 'Live pilot setup or protocol failed; check the pinned binary, Linux inputs, and any saved control metrics.\n')


if __name__ == '__main__':
    raise SystemExit(cli())
