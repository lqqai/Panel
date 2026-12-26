const config = {
  appId: 'ai.lqq.panel',
  appName: 'Panel',
  webDir: '../internal/embedfs/dist',
  server: {
    iosScheme: 'capacitor',
    cleartext: false,
  },
  ios: {
    contentInset: 'automatic',
    preferredContentMode: 'mobile',
  },
}

export default config
