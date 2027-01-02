# File: "token_counter.py"

"""Count a pinned BigPC text/tool chat; the CLI probes only synthetic inputs.

Run under an exclusive BigPC reservation. Pass only approved inputs. The
prompt fields are shared unchanged with chat completions. Omit model on the
tokenizer request: the sole advertised completion alias is rejected there.
No input or output text, token IDs, or connection details are printed.
"""

import argparse
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import shlex
import subprocess
import sys
from urllib.parse import urlsplit

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent.parent / 'rs0072'))
import bigpc


MODEL = bigpc.MODEL
Blocker = bigpc.Blocker
_REQUIRED = {'messages', 'add_generation_prompt', 'continue_final_message',
             'add_special_tokens', 'chat_template_kwargs'}


def _openapi(ssh_host, origin):
    doc = _direct(ssh_host, origin, '/openapi.json')
    paths = doc['paths']
    post = paths['/tokenize']['post']
    schemas = post['requestBody']['content']['application/json']['schema']['anyOf']
    if ('/v1/tokenize' in paths or 'post' not in paths['/v1/chat/completions']
            or not any(s.get('$ref') == '#/components/schemas/TokenizeChatRequest' for s in schemas)):
        raise Blocker('unexpected_openapi')
    return dict(root_tokenize_post=True, versioned_tokenize=False, chat_request_schema=True,
                chat_completions_post=True)


def _direct(ssh_host, origin, route, payload=None):
    parsed = urlsplit(origin)
    if (parsed.scheme != 'http' or parsed.hostname not in ('localhost', '127.0.0.1', '::1')
            or not parsed.port or parsed.username is not None or parsed.password is not None
            or parsed.path or parsed.query or parsed.fragment or ssh_host.startswith('-')):
        raise Blocker('invalid_loopback_origin')
    args = ['curl', '-q', '--noproxy', '*', '--silent', '--max-time', '30',
            '--max-filesize', '1048576', '--write-out', '\n%{http_code}']
    if payload is not None:
        args += ['--header', 'Content-Type: application/json', '--data-binary', '@-']
    output = subprocess.run(['cssh', ssh_host, shlex.join(args + [origin + route])],
                            input=json.dumps(payload) if payload is not None else '',
                            text=True, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                            check=True, timeout=40).stdout
    body, _, status = output.rpartition('\n')
    if status.strip() != '200':
        raise Blocker(f'direct_http_{status.strip()}' if status.strip() in
                      {'400', '401', '403', '404', '422', '500', '503'} else 'direct_http_error')
    result = json.loads(body)
    if not isinstance(result, dict):
        raise Blocker('invalid_response')
    return result


def _verify_model(we, ssh_host, origin):
    bigpc.endpoint_for(we.resolve())
    inventory = _direct(ssh_host, origin, '/v1/models')['data']
    if [row.get('id') for row in inventory] != [MODEL]:
        raise Blocker('model_inventory_mismatch')


def count_chat(we, ssh_host, origin, prompt):
    """Count a prompt in the verified request shape, not arbitrary API options."""
    _verify_model(we, ssh_host, origin)
    return _count(ssh_host, origin, prompt)


def _count(ssh_host, origin, prompt):
    if (not _REQUIRED <= prompt.keys() <= _REQUIRED | {'tools'}
            or prompt['chat_template_kwargs'] != {'enable_thinking': False}
            or prompt['add_generation_prompt'] is not True
            or prompt['continue_final_message'] is not False
            or prompt['add_special_tokens'] is not False):
        raise Blocker('unsupported_chat_options')
    result = _direct(ssh_host, origin, '/tokenize', dict(prompt, return_token_strs=False))
    count, ids = result.get('count'), result.get('tokens')
    if type(count) is not int or count <= 0 or not isinstance(ids, list) or count != len(ids):
        raise Blocker('invalid_token_count')
    return count


def _cases():
    messages = [dict(role='system', content='Reply with only the requested color.'),
                dict(role='user', content='What color is the imaginary tile?')]
    plain = dict(messages=messages, add_generation_prompt=True,
                 continue_final_message=False, add_special_tokens=False,
                 chat_template_kwargs={'enable_thinking': False})
    schema = dict(type='function', function=dict(
        name='tile_color', description='Look up a color in the imaginary tile catalog.',
        parameters=dict(type='object', properties={'tile': {'type': 'string'}},
                        required=['tile'], additionalProperties=False)))
    with_schema = dict(plain, tools=[schema])
    call = dict(id='call_tile_demo', type='function',
                function=dict(name='tile_color', arguments='{"tile":"demo"}'))
    full = dict(with_schema, messages=messages + [
        dict(role='assistant', content=None, tool_calls=[call]),
        dict(role='tool', tool_call_id=call['id'], content='{"color":"violet"}')])
    return {'plain_chat_control': plain, 'schema_only_control': with_schema, 'full_tool_chat': full}


def probe(we, ssh_host, origin):
    _verify_model(we, ssh_host, origin)
    openapi = _openapi(ssh_host, origin)
    report = dict(study='RS-0074', operator='rs74-host/probe', model=MODEL, pin='verified',
                  transport='cssh_loopback', openapi=openapi, exact_model_inventory=True,
                  utc=datetime.now(timezone.utc).isoformat(),
                  revision=subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip(),
                  helper_sha256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
                  binary_sha256=hashlib.sha256(we.read_bytes()).hexdigest(),
                  settings=dict(enable_thinking=False, include_reasoning=False, max_tokens=1,
                                stream=False, temperature=0, sequential=True, proxy=False, auth=False,
                                tokenizer_default_model=True,
                                add_generation_prompt=True, continue_final_message=False,
                                add_special_tokens=False),
                  tokenize_route='POST /tokenize', usage_route='POST /v1/chat/completions', cases={})
    for label, prompt in _cases().items():
        row = report['cases'][label] = {}
        phase = 'tokenize'
        try:
            row['tokenize_count'] = _count(ssh_host, origin, prompt)
            phase = 'completion'
            response = _direct(ssh_host, origin, '/v1/chat/completions', dict(
                prompt, model=MODEL, include_reasoning=False, max_tokens=1, stream=False, temperature=0))
            if response.get('model') != MODEL:
                raise Blocker('response_model_mismatch')
            choices = response.get('choices')
            if (not isinstance(choices, list) or len(choices) != 1
                    or any(choices[0]['message'].get(key) for key in ('reasoning', 'reasoning_content'))):
                raise Blocker('unexpected_completion_shape_or_reasoning')
            usage = response.get('usage')
            actual = usage.get('prompt_tokens') if isinstance(usage, dict) else None
            if type(actual) is not int or actual <= 0:
                raise Blocker('invalid_prompt_usage')
            row.update(usage_prompt_tokens=actual, delta=row['tokenize_count'] - actual,
                       reasoning_fields_empty=True)
        except Blocker as error:
            row.update(blocked_at=phase, error=str(error))
            break
    if len(report['cases']) == 3 and all('delta' in row for row in report['cases'].values()):
        plain, schema, full = (row['tokenize_count'] for row in report['cases'].values())
        report['controls'] = dict(schema_delta=schema - plain, tool_turn_delta=full - schema)
        report['exact_match'] = plain < schema < full and all(
            row['delta'] == 0 for row in report['cases'].values())
    else:
        report['exact_match'] = False
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--we', type=Path, required=True, help='Vetted RS-0072 we binary')
    parser.add_argument('--ssh-host', required=True, help='Reserved BigPC cssh alias')
    parser.add_argument('--origin', required=True, help='Direct HTTP loopback origin on BigPC')
    args = parser.parse_args()
    try:
        report = probe(args.we, args.ssh_host, args.origin)
    except (Blocker, OSError, subprocess.SubprocessError, ValueError, TypeError, KeyError,
            AttributeError, OverflowError) as error:
        raise SystemExit(type(error).__name__) from None
    print(json.dumps(report, indent=2))
    return 0 if report['exact_match'] else 1


if __name__ == '__main__':
    sys.exit(main())

# EOF: "token_counter.py"
