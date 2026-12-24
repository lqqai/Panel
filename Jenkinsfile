def runBuildShell(String scriptText) {
    env.BUILD_STAGE = env.STAGE_NAME
    def temporaryDir = pwd(tmp: true)
    def scriptFile = "${temporaryDir}/build-${env.BUILD_NUMBER}.sh"
    def logFile = "${temporaryDir}/build-${env.BUILD_NUMBER}.log"
    writeFile(file: scriptFile, text: "#!/usr/bin/env bash\nset -Eeuo pipefail\nset +x\n" + scriptText)
    withEnv(["BUILD_SCRIPT_FILE=${scriptFile}", "BUILD_LOG_FILE=${logFile}"]) {
        try {
            def status = sh(returnStatus: true, script: '''#!/usr/bin/env bash
set +x
set -o pipefail
umask 077
bash "$BUILD_SCRIPT_FILE" 2>&1 | tee "$BUILD_LOG_FILE"
''')
            if (status != 0) {
                def details = sh(returnStdout: true, script: '''#!/usr/bin/env bash
set +x
tail -n 20 "$BUILD_LOG_FILE"
''').trim()
                if (env.REGISTRY_PASSWORD) {
                    details = details.replace(env.REGISTRY_PASSWORD, '***')
                }
                details = details.replaceAll('([a-zA-Z][a-zA-Z0-9+.-]*://[^\\s/@]+:)[^\\s/@]+@', '$1***@')
                details = details.replaceAll('(?i)(\\b\\w*(?:password|passwd|token|secret|api_key)\\b\\s*[:=]\\s*)\\S+', '$1***')
                if (details.length() > 1800) {
                    details = details.substring(details.length() - 1800)
                }
                env.BUILD_ERROR = "退出码：${status}\n${details}"
                error("${env.BUILD_STAGE}执行失败，退出码：${status}")
            }
            env.BUILD_COMPLETED_STAGE = env.BUILD_STAGE
        } finally {
            sh(returnStatus: true, script: '''#!/usr/bin/env bash
set +x
rm -f -- "$BUILD_SCRIPT_FILE" "$BUILD_LOG_FILE"
''')
        }
    }
}

pipeline {
    agent any

    options {
        skipDefaultCheckout(true)
        disableConcurrentBuilds()
        timestamps()
    }

    triggers {
        githubPush()
    }

    environment {
        IMAGE_NAME = 'lqqai/panel'
        REGISTRY_HOST = 'docker.io'
        REGISTRY_CREDENTIALS_ID = 'dockerhub-lqqai'
        BARK_SERVER_URL = 'https://bark.lqq.ai'
        // Secret text 保存 Bark 推送密钥，留空时跳过通知。
        NOTIFY_CREDENTIALS_ID = 'bark'
    }

    stages {
        stage('拉取代码') {
            steps {
                script {
                    env.BUILD_STAGE = env.STAGE_NAME
                    def revision = checkout scm
                    env.BUILD_REPOSITORY = revision.GIT_URL
                    env.BUILD_BRANCH = revision.GIT_BRANCH
                    env.BUILD_COMMIT = revision.GIT_COMMIT
                    env.BUILD_SHORT_SHA = sh(returnStdout: true, script: 'git rev-parse --short=7 HEAD').trim()
                    def desc = sh(returnStdout: true, script: 'git describe --tags --always 2>/dev/null || echo v1.0.10').trim()
                    env.BUILD_VERSION = desc ?: 'v1.0.10'
                    env.BUILD_SUBJECT = sh(returnStdout: true, script: 'git log -1 --format=%s').trim()
                    env.BUILD_IMAGE = "${env.IMAGE_NAME}:latest"
                    env.BUILD_SHA_IMAGE = "${env.IMAGE_NAME}:${env.BUILD_SHORT_SHA}"
                    env.BUILD_COMPLETED_STAGE = env.BUILD_STAGE
                }
            }
        }

        stage('构建并推送 Docker 镜像') {
            steps {
                script { env.BUILD_STAGE = env.STAGE_NAME }
                withCredentials([
                    usernamePassword(credentialsId: env.REGISTRY_CREDENTIALS_ID,
                        usernameVariable: 'REGISTRY_USER', passwordVariable: 'REGISTRY_PASSWORD')
                ]) {
                    runBuildShell '''
set +x
build_context="$(mktemp -d)"
export DOCKER_CONFIG="$(mktemp -d)"
trap 'rm -rf -- "$DOCKER_CONFIG" "$build_context"' EXIT
git archive --format=tar "$BUILD_COMMIT" | tar -xf - -C "$build_context"
printf '%s' "$REGISTRY_PASSWORD" | docker login "$REGISTRY_HOST" \
  --username "$REGISTRY_USER" --password-stdin
docker build --progress plain \
  --build-arg "VERSION=$BUILD_VERSION" \
  --build-arg "COMMIT=$BUILD_SHORT_SHA" \
  --label "org.opencontainers.image.revision=$BUILD_COMMIT" \
  --label "org.opencontainers.image.source=https://github.com/lqqai/Panel" \
  -f "$build_context/Dockerfile" \
  -t "$BUILD_IMAGE" \
  -t "$BUILD_SHA_IMAGE" \
  "$build_context"
docker push "$BUILD_IMAGE"
docker push "$BUILD_SHA_IMAGE"
docker image rm "$BUILD_SHA_IMAGE" >/dev/null 2>&1 || true

# Prune old Docker Hub tags, keeping only latest and the current commit SHA tag.
if [ "$REGISTRY_HOST" = "docker.io" ] || [ "$REGISTRY_HOST" = "index.docker.io" ]; then
  if command -v curl >/dev/null 2>&1 && command -v python3 >/dev/null 2>&1; then
    DH_JWT="$(python3 -c 'import json,os,urllib.request
req=urllib.request.Request(
  "https://hub.docker.com/v2/users/login/",
  data=json.dumps({"username":os.environ["REGISTRY_USER"],"password":os.environ["REGISTRY_PASSWORD"]}).encode(),
  headers={"Content-Type":"application/json"},
  method="POST"
)
with urllib.request.urlopen(req, timeout=15) as r:
  print(json.loads(r.read().decode()).get("token",""))' 2>/dev/null || true)"
    unset REGISTRY_PASSWORD
    if [ -n "$DH_JWT" ]; then
      IMAGE_REPO="$IMAGE_NAME" KEEP_SHA="$BUILD_SHORT_SHA" DH_JWT="$DH_JWT" python3 -c 'import json,os,urllib.request,urllib.error
repo=os.environ["IMAGE_REPO"]
keep={"latest", os.environ["KEEP_SHA"]}
hdr={"Authorization":"JWT "+os.environ["DH_JWT"]}
url=f"https://hub.docker.com/v2/repositories/{repo}/tags/?page_size=100"
deleted=0
failed=0
while url:
  req=urllib.request.Request(url, headers=hdr)
  with urllib.request.urlopen(req, timeout=20) as r:
    data=json.loads(r.read().decode())
  for it in data.get("results", []):
    name=it.get("name","")
    if not name or name in keep:
      continue
    dreq=urllib.request.Request(f"https://hub.docker.com/v2/repositories/{repo}/tags/{name}/", headers=hdr, method="DELETE")
    try:
      with urllib.request.urlopen(dreq, timeout=15):
        deleted+=1
    except urllib.error.HTTPError as e:
      failed+=1
  url=data.get("next")
print(f"[Docker Hub] pruned {deleted} old tag(s), failed {failed}")' || echo "[Docker Hub] tag cleanup skipped (token may lack delete permission)"
      unset DH_JWT
    else
      echo "[Docker Hub] unable to obtain JWT for tag cleanup"
    fi
  else
    unset REGISTRY_PASSWORD
  fi
else
  unset REGISTRY_PASSWORD
fi
'''
                }
            }
        }
    }

    post {
        always {
            script {
                if (!env.NOTIFY_CREDENTIALS_ID?.trim()) {
                    echo '未配置通知凭据，跳过镜像推送通知'
                    return
                }
                def result = currentBuild.currentResult
                def completedAt = new Date().format('yyyy-MM-dd HH:mm:ss', TimeZone.getTimeZone('Asia/Shanghai'))
                def durationSeconds = ((System.currentTimeMillis() - currentBuild.startTimeInMillis) / 1000).longValue()
                def title = "${env.JOB_NAME} 镜像推送${result == 'SUCCESS' ? '成功' : result == 'ABORTED' ? '已中止' : '失败'}"
                def message = "${title}\n" +
                    "构建编号：#${env.BUILD_NUMBER}\n" +
                    "${result == 'SUCCESS' ? '完成阶段' : '停止阶段'}：${env.BUILD_STAGE ?: '流水线初始化'}\n" +
                    "最后完成阶段：${env.BUILD_COMPLETED_STAGE ?: '无'}\n" +
                    "仓库：${env.BUILD_REPOSITORY ?: '尚未获取'}\n" +
                    "分支：${env.BUILD_BRANCH ?: '尚未获取'}\n" +
                    "提交版本：${env.BUILD_COMMIT ?: '尚未获取'}\n" +
                    "提交说明：${env.BUILD_SUBJECT ?: '尚未获取'}\n" +
                    "${result == 'SUCCESS' ? '已推送镜像' : '目标镜像'}：${env.BUILD_IMAGE ?: '尚未确定'}${env.BUILD_SHA_IMAGE ? ', ' + env.BUILD_SHA_IMAGE : ''}\n" +
                    "完成时间：${completedAt}（北京时间）\n" +
                    "总耗时：${durationSeconds.intdiv(60)} 分 ${durationSeconds % 60} 秒\n"
                if (result != 'SUCCESS') {
                    message += "失败详情：\n${env.BUILD_ERROR ?: '该阶段未完成，具体错误请查看控制台输出。'}\n"
                }
                message += "构建记录：${env.BUILD_URL}\n控制台输出：${env.BUILD_URL}console"
                while (groovy.json.JsonOutput.toJson([body: message]).getBytes('UTF-8').length > 3000) {
                    message = message.substring(0, message.length() - 1)
                }
                def payloadFile = "${pwd(tmp: true)}/notification-${env.BUILD_NUMBER}.txt"
                writeFile(file: payloadFile, text: message)
                try {
                    withCredentials([string(credentialsId: env.NOTIFY_CREDENTIALS_ID, variable: 'BARK_KEY')]) {
                        withEnv(["NOTIFY_PAYLOAD=${payloadFile}", "NOTIFY_TITLE=${title}"]) {
                            def status = sh(returnStatus: true, script: '''#!/usr/bin/env bash
set +x
curl --fail --silent --show-error --connect-timeout 10 --max-time 20 \
  --output /dev/null \
  --data-urlencode "device_key=$BARK_KEY" --data-urlencode "title=$NOTIFY_TITLE" \
  --data-urlencode "body@$NOTIFY_PAYLOAD" --data-urlencode "group=$JOB_NAME" \
  --data-urlencode "url=${BUILD_URL}console" "$BARK_SERVER_URL/push"
''')
                            if (status != 0) {
                                echo "镜像推送结果通知发送失败，curl 退出码：${status}"
                            }
                        }
                    }
                } catch (Exception error) {
                    echo '镜像推送结果通知发送失败，请检查 Bark 推送密钥和服务地址'
                }
            }
        }
    }
}
