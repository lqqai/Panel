export interface DNSProviderOption {
  value: string
  label: string
  template: string
}

export const DNS_PROVIDER_OPTIONS: DNSProviderOption[] = [
  {
    value: 'cloudflare',
    label: 'Cloudflare',
    template: '{\n  "api_token": ""\n}',
  },
  {
    value: 'dnspod',
    label: 'DNSPod (Legacy)',
    template: '{\n  "login_token": "ID,TOKEN"\n}',
  },
  {
    value: 'tencentcloud',
    label: 'Tencent Cloud DNSPod (API 3.0)',
    template: '{\n  "secret_id": "",\n  "secret_key": ""\n}',
  },
  {
    value: 'alidns',
    label: 'AliDNS (阿里云)',
    template: '{\n  "access_key_id": "",\n  "access_key_secret": ""\n}',
  },
  {
    value: 'huaweicloud',
    label: 'Huawei Cloud DNS (华为云)',
    template: '{\n  "access_key": "",\n  "secret_key": "",\n  "endpoint": "https://dns.myhuaweicloud.com"\n}',
  },
  {
    value: 'porkbun',
    label: 'Porkbun',
    template: '{\n  "apikey": "",\n  "secretapikey": ""\n}',
  },
  {
    value: 'route53',
    label: 'AWS Route 53',
    template: '{\n  "access_key_id": "",\n  "secret_access_key": ""\n}',
  },
]

export function getDNSCredentialTemplate(provider: string): string {
  return DNS_PROVIDER_OPTIONS.find((p) => p.value === provider)?.template || '{}'
}
