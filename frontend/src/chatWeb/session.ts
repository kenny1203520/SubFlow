export interface ChatWebSession { token: string; expiresAt: string; groupId: string; platform: string }

const storageKey = 'subflow-chat-session'

/**
 * Keeps the chat page's token for the life of the tab only. sessionStorage
 * lets a reload continue; webviews that refuse it fall back to memory.
 */
export class ChatSessionStore {
  private memory: ChatWebSession | null = null

  // The server alone decides expiry: a phone with a wrong clock must not.
  load(): ChatWebSession | null {
    let session = this.memory
    if (!session) {
      try { session = JSON.parse(sessionStorage.getItem(storageKey) ?? 'null') as ChatWebSession | null } catch { session = null }
    }
    this.memory = session
    return session
  }

  save(session: ChatWebSession) {
    this.memory = session
    try { sessionStorage.setItem(storageKey, JSON.stringify(session)) } catch { /* memory only */ }
  }

  clear() {
    this.memory = null
    try { sessionStorage.removeItem(storageKey) } catch { /* memory only */ }
  }
}
