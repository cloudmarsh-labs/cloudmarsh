import { cp, mkdir, readdir, readFile } from 'node:fs/promises'
import path from 'node:path'

function safeSegment(value) {
  return String(value || 'default').replace(/[^a-zA-Z0-9._-]/g, '_').slice(0, 120) || 'default'
}

export function conversationWorkspace(root, conversationId) {
  return path.join(root, safeSegment(conversationId))
}

async function exists(pathname) {
  try {
    await readdir(pathname)
    return true
  } catch {
    return false
  }
}

export async function installSkills({ skillsDir, workspace, logger = console }) {
  await mkdir(workspace, { recursive: true })
  const target = path.join(workspace, '.dsh', 'skills')
  if (!(await exists(skillsDir))) {
    logger.warn?.(`[skills] skills directory not found: ${skillsDir}`)
    await mkdir(target, { recursive: true })
    return target
  }
  await mkdir(target, { recursive: true })
  await cp(skillsDir, target, { recursive: true, force: true })
  return target
}

export async function listSkills(skillsDir) {
  try {
    const entries = await readdir(skillsDir, { withFileTypes: true })
    const skills = []
    for (const entry of entries) {
      if (entry.isDirectory()) {
        const file = path.join(skillsDir, entry.name, 'SKILL.md')
        try {
          const content = await readFile(file, 'utf8')
          const name = content.match(/^name:\s*(.+)$/m)?.[1]?.trim() || entry.name
          const description = content.match(/^description:\s*(.+)$/m)?.[1]?.trim() || ''
          skills.push({ name, description, file: entry.name })
        } catch {
          // Ignore incomplete skill directories.
        }
      } else if (entry.isFile() && entry.name.endsWith('.md')) {
        skills.push({ name: entry.name.replace(/\.md$/, ''), description: '', file: entry.name })
      }
    }
    return skills.sort((a, b) => a.name.localeCompare(b.name))
  } catch {
    return []
  }
}
