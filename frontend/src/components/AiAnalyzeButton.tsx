import { Button } from '@heroui/react'
import { Sparkles } from 'lucide-react'
import { useI18n } from '../lib/i18n'

export function dispatchAiAnalyze(scene: string, prompt: string, context?: string) {
  window.dispatchEvent(
    new CustomEvent('panel:ai-analyze', {
      detail: {
        scene,
        prompt: context ? `${prompt}\n\n\`\`\`\n${context.slice(-6000)}\n\`\`\`` : prompt,
      },
    }),
  )
}

export function AiAnalyzeButton({
  scene,
  prompt,
  context,
  label,
  size = 'sm',
  className = '',
}: {
  scene: string
  prompt: string
  context?: string
  label?: string
  size?: 'sm' | 'md'
  className?: string
}) {
  const { t } = useI18n()
  return (
    <Button
      size={size}
      variant="outline"
      className={className}
      onPress={() => dispatchAiAnalyze(scene, prompt, context)}
    >
      <Sparkles className="w-3.5 h-3.5 mr-1" />
      <span>{label || t('AI 分析', 'AI Analyze')}</span>
    </Button>
  )
}
