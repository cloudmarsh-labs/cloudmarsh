import { ref } from 'vue'

import type { AIConversation, AIMessage, AIToolCall } from '../types/ai'

export const aiTaskConsoleState = {
  conversations: ref<AIConversation[]>([]),
  activeConversationId: ref(''),
  messages: ref<AIMessage[]>([]),
  toolCalls: ref<AIToolCall[]>([]),
  draft: ref(''),
  sending: ref(false),
  confirmingToolCallId: ref(''),
  deletingConversationId: ref(''),
  streamingMessageId: ref(''),
  statusText: ref(''),
  errorMessage: ref('')
}
