/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
/**
 * Prototype build: a slim LobeHub icon loader.
 * The full `@lobehub/icons` barrel (plus antd) is several MB; the KeyDispatch
 * prototype only needs the channel-type icons, imported per file below.
 * Same signature as the original `getLobeIcon(name, size)`.
 */
import { Server } from 'lucide-react'
import type React from 'react'

import { IconSub2api } from '@/assets/custom/icon-sub2api'
import Ai360Icon from '@lobehub/icons/es/Ai360/components/Color'
import AwsIcon from '@lobehub/icons/es/Aws/components/Color'
import AzureIcon from '@lobehub/icons/es/Azure/components/Color'
import BaiduIcon from '@lobehub/icons/es/Baidu/components/Color'
import ClaudeIcon from '@lobehub/icons/es/Claude/components/Color'
import CloudflareIcon from '@lobehub/icons/es/Cloudflare/components/Color'
import CohereIcon from '@lobehub/icons/es/Cohere/components/Color'
import CozeIcon from '@lobehub/icons/es/Coze/components/Mono'
import DeepSeekIcon from '@lobehub/icons/es/DeepSeek/components/Color'
import DifyIcon from '@lobehub/icons/es/Dify/components/Color'
import DoubaoIcon from '@lobehub/icons/es/Doubao/components/Color'
import FastGPTIcon from '@lobehub/icons/es/FastGPT/components/Color'
import GeminiIcon from '@lobehub/icons/es/Gemini/components/Color'
import GoogleIcon from '@lobehub/icons/es/Google/components/Color'
import HunyuanIcon from '@lobehub/icons/es/Hunyuan/components/Color'
import JimengIcon from '@lobehub/icons/es/Jimeng/components/Color'
import JinaIcon from '@lobehub/icons/es/Jina/components/Mono'
import KlingIcon from '@lobehub/icons/es/Kling/components/Color'
import MidjourneyIcon from '@lobehub/icons/es/Midjourney/components/Mono'
import MinimaxIcon from '@lobehub/icons/es/Minimax/components/Color'
import MistralIcon from '@lobehub/icons/es/Mistral/components/Color'
import MoonshotIcon from '@lobehub/icons/es/Moonshot/components/Mono'
import NewAPIIcon from '@lobehub/icons/es/NewAPI/components/Color'
import OllamaIcon from '@lobehub/icons/es/Ollama/components/Mono'
import OpenAIIcon from '@lobehub/icons/es/OpenAI/components/Mono'
import OpenRouterIcon from '@lobehub/icons/es/OpenRouter/components/Color'
import PerplexityIcon from '@lobehub/icons/es/Perplexity/components/Color'
import QwenIcon from '@lobehub/icons/es/Qwen/components/Color'
import ReplicateIcon from '@lobehub/icons/es/Replicate/components/Mono'
import SiliconCloudIcon from '@lobehub/icons/es/SiliconCloud/components/Color'
import SparkIcon from '@lobehub/icons/es/Spark/components/Color'
import SunoIcon from '@lobehub/icons/es/Suno/components/Mono'
import ViduIcon from '@lobehub/icons/es/Vidu/components/Color'
import VolcengineIcon from '@lobehub/icons/es/Volcengine/components/Color'
import XAIIcon from '@lobehub/icons/es/XAI/components/Mono'
import XinferenceIcon from '@lobehub/icons/es/Xinference/components/Color'
import YiIcon from '@lobehub/icons/es/Yi/components/Color'
import ZhipuIcon from '@lobehub/icons/es/Zhipu/components/Color'

type IconComp = React.ComponentType<{ size?: number; style?: React.CSSProperties }>
const ICONS: Record<string, IconComp> = {
  Ai360: Ai360Icon,
  Aws: AwsIcon,
  Azure: AzureIcon,
  Baidu: BaiduIcon,
  Claude: ClaudeIcon,
  Cloudflare: CloudflareIcon,
  Cohere: CohereIcon,
  Coze: CozeIcon,
  DeepSeek: DeepSeekIcon,
  Dify: DifyIcon,
  Doubao: DoubaoIcon,
  FastGPT: FastGPTIcon,
  Gemini: GeminiIcon,
  Google: GoogleIcon,
  Hunyuan: HunyuanIcon,
  Jimeng: JimengIcon,
  Jina: JinaIcon,
  Kling: KlingIcon,
  Midjourney: MidjourneyIcon,
  Minimax: MinimaxIcon,
  Mistral: MistralIcon,
  Moonshot: MoonshotIcon,
  NewAPI: NewAPIIcon,
  Ollama: OllamaIcon,
  OpenAI: OpenAIIcon,
  OpenRouter: OpenRouterIcon,
  Perplexity: PerplexityIcon,
  Qwen: QwenIcon,
  Replicate: ReplicateIcon,
  SiliconCloud: SiliconCloudIcon,
  Spark: SparkIcon,
  Suno: SunoIcon,
  Vidu: ViduIcon,
  Volcengine: VolcengineIcon,
  XAI: XAIIcon,
  Xinference: XinferenceIcon,
  Yi: YiIcon,
  Zhipu: ZhipuIcon,
  Sub2API: IconSub2api as IconComp,
}

export function getLobeIcon(iconName: string | undefined | null, size: number = 20): React.ReactNode {
  const base = String(iconName || '').split('.')[0].trim()
  const Icon = ICONS[base]
  if (!Icon) {
    return <Server style={{ width: size, height: size }} className='text-muted-foreground' aria-hidden='true' />
  }
  return <Icon size={size} />
}
