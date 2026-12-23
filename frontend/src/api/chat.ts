import type { ApiClient } from './client'

export interface ChatLinkCode { code: string; command: string; expiresAt: string }
export interface ChatIdentity { id: string; platform: string; displayName: string; createdAt: string }
export interface ChatPlatformField { key: string; secret: boolean; required: boolean }
export interface ChatPlatform {
  platform: string
  fields: ChatPlatformField[]
  enabled: boolean
  settings: Record<string, string>
  secretsSet: Record<string, boolean>
  webhookPath: string
  /** Empty until a public application URL is configured. */
  webhookUrl: string
}
export interface ChatPlatformInput { enabled: boolean; secrets: Record<string, string>; settings: Record<string, string> }
export interface ChatBinding { id: string; platform: string; groupId: string; pushEnabled: boolean; createdAt: string }

/** Translation keys of a platform setting's label and help, from its snake_case name. */
export function chatFieldKeys(field: string) {
  const name = field.split('_').map(part => part.charAt(0).toUpperCase() + part.slice(1)).join('')
  return { label: `chatField${name}`, help: `chatHelp${name}` }
}

const platformNames: Record<string, string> = { telegram: 'Telegram', discord: 'Discord', line: 'LINE' }
export function chatPlatformName(id: string) { return platformNames[id] ?? id }

/** The signed-in settings endpoints of the chat bot. */
export class ChatSettingsApi {
  private client: ApiClient
  constructor(client: ApiClient) { this.client = client }

  async issueLinkCode() { return (await this.client.post<ChatLinkCode>('/chat/link/codes')).data }
  async identities() { return (await this.client.get<ChatIdentity[] | null>('/chat/identities')).data ?? [] }
  async removeIdentity(id: string) { await this.client.delete(`/chat/identities/${encodeURIComponent(id)}`) }

  async platforms() { return (await this.client.get<ChatPlatform[] | null>('/system/chatbot/platforms')).data ?? [] }
  async savePlatform(platform: string, input: ChatPlatformInput) {
    return (await this.client.request<ChatPlatform>(`/system/chatbot/platforms/${encodeURIComponent(platform)}`, { method: 'PUT', body: JSON.stringify(input) })).data
  }

  async bindings(groupId: string) { return (await this.client.get<ChatBinding[] | null>(`/groups/${groupId}/chat-bindings`)).data ?? [] }
  async setPush(groupId: string, id: string, pushEnabled: boolean) {
    return (await this.client.patch<ChatBinding>(`/groups/${groupId}/chat-bindings/${encodeURIComponent(id)}`, { pushEnabled })).data
  }
  async unbind(groupId: string, id: string) { await this.client.delete(`/groups/${groupId}/chat-bindings/${encodeURIComponent(id)}`) }
}
