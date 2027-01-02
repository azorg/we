import http.server, json, os, pathlib, re, shlex, shutil, subprocess, sys, threading, time

root = pathlib.Path(sys.argv[1]).resolve()
label = sys.argv[2]
base = pathlib.Path(__import__('tempfile').mkdtemp(prefix='smoke-' + label + '-', dir=root.parent))
home, ws, agent, session, tools = [base / p for p in ('home', 'ws', 'agent', 'sessions', 'bin')]
for p in (home, ws, agent, session, tools):
    p.mkdir()
ext = agent / 'ext' / 'voice'
shutil.copytree(root / 'extensions/voice', ext, ignore=shutil.ignore_patterns('voice_helper.py'))
if label == 'remap':
    (agent / 'ext-config').mkdir()
    (agent / 'ext-config' / 'voice.yaml').write_text('read_shortcut: alt+j\n')
key = 'M-j' if label == 'remap' else 'M-r'
# Only executable on the application's PATH; fail closed and record any invocation.
stub = tools / 'we-voice-helper'
stub.write_text('#!/bin/sh\nprintf "disabled audio stub invoked\\n" >> "$VOICE_STUB_LOG"\nexit 99\n')
stub.chmod(0o700)
release, received = threading.Event(), threading.Event()
requests = []
final = 'BUG-0213-MOCK-FINAL'
class Mock(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass
    def do_GET(self):
        self.send_error(404)
    def do_POST(self):
        body = self.rfile.read(int(self.headers['Content-Length']))
        requests.append((self.path, json.loads(body)))
        received.set()
        if not release.wait(20):
            self.send_error(504)
            return
        data = json.dumps({'id':'msg1','type':'message','role':'assistant','model':'m1',
                           'content':[{'type':'text','text':final}], 'stop_reason':'end_turn'}).encode()
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)

server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Mock)
threading.Thread(target=server.serve_forever, daemon=True).start()
port = server.server_address[1]
(agent / 'config.yaml').write_text('permission-mode: full-access\ntheme: dark\n')
(agent / 'models.yaml').write_text(f'''default-model: mock/m1
providers:
  mock:
    api: anthropic-messages
    base-url: http://127.0.0.1:{port}
    api-key-env: MOCK_KEY
    models:
      m1: {{}}
''')
clientenv = dict(PATH='/usr/bin:/bin', HOME=str(home), LANG='C.UTF-8')
env = dict(PATH=str(tools), HOME=str(home), LANG='C.UTF-8', TERM='xterm-256color',
           WE_AGENT_DIR=str(agent), WE_SESSION_DIR=str(session), WE_MINILLM_URL=f'http://127.0.0.1:{port}', MOCK_KEY='test-key',
           XDG_CONFIG_HOME=str(home / 'config'), XDG_CACHE_HOME=str(home / 'cache'),
           XDG_DATA_HOME=str(home / 'data'), VOICE_STUB_LOG=str(base / 'audio.log'))
socket = str(base / 'tmux.sock')
trace = base / 'trace'
argv = ['/usr/bin/tmux', '-S', socket, '-f', '/dev/null']
def tm(*args):
    return subprocess.check_output([*argv, *args], env=clientenv, text=True, stderr=subprocess.STDOUT)
def cap():
    return tm('capture-pane','-p','-t','voice:0.0')
def wait(pred, name, seconds=6):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        text = cap()
        if pred(text):
            (base / (name + '.txt')).write_text(text)
            return text
        time.sleep(.035)
    raise AssertionError((name, cap()))
def send(*args):
    tm('send-keys','-t','voice:0.0',*args)

def say_status():
    send('-l','/say-read status')
    send('Enter')

cmd = ['/usr/bin/env','-i',*[f'{k}={v}' for k,v in env.items()],'/usr/bin/strace','-qq','-f','-s','250',
       '-e','trace=%network,openat,execve','-o',str(trace),str(root/'bin/we'),'tui','--no-session']
try:
    tm('new-session','-d','-x','80','-y','24','-s','voice','-c',str(ws),shlex.join(cmd))
    assert tm('display-message','-p','-t','voice:0.0','#{pane_width}x#{pane_height}').strip() == '80x24'
    wait(lambda t: 'mock/m1' in t, 'startup')
    send(key)
    wait(lambda t: 'Voice reading: on' in t, 'idle-on')
    send(key)
    wait(lambda t: 'Voice reading: off' in t, 'idle-off')
    send('-l','BUG-0213-SMOKE')
    send('Enter')
    assert received.wait(6), 'no request received'
    busy = lambda t: bool(re.search(r'\bWorking\b',t)) and final not in t
    wait(busy, 'busy')
    latest = lambda t: re.findall(r'Voice reading: (on|off)', t)[-1:]
    assert latest(cap()) == ['off']
    if label == 'remap':
        send('M-r')
        end = time.monotonic() + .5
        while time.monotonic() < end:
            text = cap()
            assert busy(text) and latest(text) == ['off'], text
            time.sleep(.035)
        (base/'busy-unmapped.txt').write_text(text)
    for mode in (['on'] if label == 'before' else ['on','off']):
        send(key)
        if label == 'before':
            end = time.monotonic() + 1.3
            while time.monotonic() < end:
                text = cap()
                assert busy(text) and latest(text) == ['off'], text
                time.sleep(.035)
            (base / 'busy-no-toggle.txt').write_text(text)
        else:
            wait(lambda t: busy(t) and latest(t) == [mode],
                 'busy-' + mode)
    assert len(requests) == 1 and requests[0][0].endswith('/messages'), requests
    assert 'BUG-0213-SMOKE' in json.dumps(requests[0][1]), requests
    assert 'voice-v1' not in json.dumps(requests[0][1]), requests
    release.set()
    wait(lambda t: final in t and 'Working' not in t, 'final')
    send('-l','BUG-0213-EDITOR-READY')
    wait(lambda t: 'BUG-0213-EDITOR-READY' in t, 'editor')
finally:
    release.set()
    subprocess.run([*argv, 'kill-server'], env=clientenv, capture_output=True)
    server.shutdown()
    server.server_close()

t = trace.read_text()
assert not (base / 'audio.log').exists(), 'audio stub invoked'
assert not re.search('/dev/(snd|dsp)|/pulse/native|/pipewire-',t), 'audio access attempted'
assert t.count('execve(') == 1, [l for l in t.splitlines() if 'execve(' in l]
network = [l for l in t.splitlines() if ('connect(' in l or 'sendto(' in l or 'sendmsg(' in l or 'sendmmsg(' in l)]
assert any('127.0.0.1' in l and f'htons({port})' in l for l in network), network
assert all('127.0.0.1' in l and f'htons({port})' in l for l in network), network
print(f'{label} ({base.name}): 80x24, {key}, idle on/off, busy {"no toggle (expected bug)" if label == "before" else "on/off"}, final, editor ready, one POST; strace loopback only, no audio access or helper execution')
