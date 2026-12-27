# Panel Android App Packaging Scaffold (Capacitor)

复用 `../internal/embedfs/dist` 构建产物，通过 **Bearer Token (`X-Panel-Client: mobile-app`) + `X-Entrance-Code`** 连接 Panel 主控。

## 构建步骤
```bash
cd frontend && pnpm build
cd ../mobile-android
npm install
npx cap add android
npx cap sync android
npx cap open android
```
在 Android Studio 中配置签名并导出 APK / AAB。
