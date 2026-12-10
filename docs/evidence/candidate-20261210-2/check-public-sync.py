"""Anonymous read-only checks; never use local Docker credentials or publish data."""
import json
import re
import urllib.error
import urllib.parse
import urllib.request

base = 'https://hub.vlb.cn'
paths = ['/v2/'] + [f'/v2/public/{name}/{suffix}' for name in ['xfer-sync', 'registry-sync'] for suffix in ['tags/list', 'manifests/1.3.1']]
for path in paths:
    request = urllib.request.Request(base + path, headers={'Accept': 'application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.v2+json'})
    try:
        response = urllib.request.urlopen(request, timeout=20)
    except urllib.error.HTTPError as error:
        response = error
    challenge = response.headers.get('WWW-Authenticate', '')
    result = {'url': base + path, 'status': response.code, 'challenge': challenge}
    if response.code == 401 and challenge.lower().startswith('bearer '):
        params = dict(re.findall(r'(\w+)="([^"]*)"', challenge))
        realm = params.pop('realm', '')
        assert realm.startswith('https://'), 'refuse non-HTTPS token endpoint'
        token_url = realm + '?' + urllib.parse.urlencode(params)
        try:
            token_doc = json.load(urllib.request.urlopen(token_url, timeout=20))
            token = token_doc.get('token') or token_doc.get('access_token')
            assert token, 'no anonymous token returned'
            request.add_header('Authorization', 'Bearer ' + token)
            with urllib.request.urlopen(request, timeout=20) as authenticated:
                result['anonymous_token_status'] = authenticated.code
                if path.endswith('tags/list'):
                    result['tags'] = json.load(authenticated).get('tags')
                else:
                    result['digest'] = authenticated.headers.get('Docker-Content-Digest')
        except (urllib.error.HTTPError, AssertionError) as error:
            result['anonymous_token_status'] = getattr(error, 'code', str(error))
    elif response.code == 401:
        result['conclusion'] = 'No Bearer realm/service/scope in challenge; anonymous token flow unavailable; tag existence unconfirmed'
    elif response.code == 200 and path.endswith('tags/list'):
        result['tags'] = json.load(response).get('tags')
    print(json.dumps(result, ensure_ascii=False), flush=True)
