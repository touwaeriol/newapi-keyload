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
/* Prototype build: tiny stand-ins for the few react-icons/si brand icons used. */
import { CreditCard, GitBranch, MessageCircle, Terminal, Wallet } from 'lucide-react'
import type React from 'react'

type P = { size?: number | string; className?: string; style?: React.CSSProperties }
const mk = (I: React.ComponentType<{ size?: number | string; className?: string; style?: React.CSSProperties }>) =>
  function Icon(props: P) {
    return <I size={props.size ?? 16} className={props.className} style={props.style} />
  }
export const SiGithub = mk(GitBranch)
export const SiDiscord = mk(MessageCircle)
export const SiWechat = mk(MessageCircle)
export const SiLinux = mk(Terminal)
export const SiAlipay = mk(Wallet)
export const SiStripe = mk(CreditCard)
