import YAML from 'yaml'

type YAMLScalarValue = string | number | boolean

export function patchYamlScalarPath(yaml: string, path: string[], value: YAMLScalarValue) {
  const document = YAML.parseDocument(yaml || '{}')
  if (document.errors.length > 0) {
    return yaml
  }
  const current = document.getIn(path)
  if (yamlScalarEquals(current, value)) {
    return yaml
  }
  document.setIn(path, value)
  return document.toString()
}

export function deleteYamlPath(yaml: string, path: string[]) {
  const document = YAML.parseDocument(yaml || '{}')
  if (document.errors.length > 0) {
    return yaml
  }
  if (document.getIn(path) === undefined) {
    return yaml
  }
  document.deleteIn(path)
  return document.toString()
}

function yamlScalarEquals(current: unknown, expected: YAMLScalarValue) {
  if (typeof expected === 'number') {
    return Number(current) === expected
  }
  return String(current ?? '') === String(expected)
}
