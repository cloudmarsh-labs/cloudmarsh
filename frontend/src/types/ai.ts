export type AIMessageRole = 'user' | 'assistant' | 'system_summary'
export type AIToolRisk = 'readonly' | 'draft' | 'medium' | 'high'
export type AIToolCallStatus = 'planned' | 'running' | 'success' | 'failed' | 'canceled'

export interface AIConversation {
  id: string
  tenantId: string
  userId: string
  title: string
  page: string
  contextType: string
  contextId: string
  createdAt: string
  updatedAt: string
}

export interface AIMessage {
  id: string
  conversationId: string
  role: AIMessageRole
  content: string
  intent?: string
  entityType?: string
  entityId?: string
  createdAt: string
}

export interface AIToolCall {
  id: string
  conversationId: string
  messageId: string
  toolName: string
  riskLevel: AIToolRisk
  status: AIToolCallStatus
  inputJson: string
  outputJson: string
  error?: string
  createdAt: string
  updatedAt: string
  finishedAt?: string
}

export interface AITaskConsoleContext {
  page: string
  selectedJobId?: string
  selectedSourceId?: string
  selectedDagId?: string
  visiblePanel?: string
}

export interface AITaskConsoleMessagePayload {
  conversationId?: string
  message: string
  context: AITaskConsoleContext
}

export interface AITaskConsoleCandidate {
  id: string
  name: string
  type: string
  description: string
}

export interface AITaskConsoleResponse {
  conversation: AIConversation
  userMessage?: AIMessage
  assistantMessage: AIMessage
  toolCalls: AIToolCall[]
  intent: string
  entityType?: string
  entityId?: string
  candidates?: AITaskConsoleCandidate[]
  requiresSelection: boolean
}
