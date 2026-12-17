import { ApiError } from '../api'

export function rateLimitMessage(error: ApiError): string {
  const minutes = error.retryAfter ? Math.max(1, Math.ceil(error.retryAfter / 60)) : null
  if (minutes === null) return 'Demasiadas tentativas. Tenta daqui a pouco.'
  return `Demasiadas tentativas. Tenta daqui a ${minutes} ${minutes === 1 ? 'minuto' : 'minutos'}.`
}

const exact: Record<string, string> = {
  'invalid email or password': 'O email ou a palavra-passe não estão certos.',
  'authentication required': 'Entra na tua conta para continuar.',
  'you did not write this game': 'Só quem escreveu o jogo o pode alterar.',
  'internal server error': 'Algo correu mal no servidor. Tenta outra vez.',
  'this draft is not ready to publish': 'O rascunho ainda não está pronto a publicar.',
  'you need admin permissions': 'Só quem administra a biblioteca pode fazer isto.',
  'you must be a member of the organization': 'Só os membros da organização podem fazer isto.',
  'current password is incorrect': 'A palavra-passe atual não está certa.',
  'too many attempts, try again later': 'Demasiadas tentativas. Tenta daqui a pouco.',
  'not found': 'Não encontrámos o que procuras.',
  'still referenced by other records':
    'Isto ainda é usado noutros registos. Remove primeiro essas ligações.',
  'already exists': 'Isto já existe.',
  'this game has variations': 'Este jogo tem variações. Apaga-as também ou apaga-as primeiro.',
  'attach an image in the file field': 'Escolhe uma foto para enviar.',
  'only JPEG, PNG and WebP images are accepted': 'A foto tem de ser JPEG, PNG ou WebP.',
  'the image is too large': 'A foto é grande demais. Escolhe uma mais pequena.',
  'invalid request': 'Confirma os dados e tenta outra vez.',

  'that email is already registered': 'Esse email já tem conta. Usa outro ou entra.',
  'a family with that name already exists':
    'Já existe uma família com esse nome. Escolhe outro nome.',
  'a category with that name already exists in this family':
    'Já existe uma etiqueta com esse nome nesta família. Escolhe outro nome.',
  'a location with that name already exists':
    'Já existe um local com esse nome. Escolhe outro nome.',
  'a material with that name already exists':
    'Já existe um material com esse nome. Escolhe outro nome.',
  'another block already occupies that position':
    'Outra secção já ocupa essa posição. Recarrega a página.',
  'that user is already an author of this game': 'Essa pessoa já é autora deste jogo.',
  'that category is already on this game': 'Essa etiqueta já está neste jogo.',
  'that location is already on this game': 'Esse local já está neste jogo.',
  'that material is already on this game': 'Esse material já está neste jogo.',
  'that game is already listed as an inspiration': 'Esse jogo já está na lista de inspirações.',
  'that email already has an open invitation': 'Esse email já tem um convite em aberto.',
  'you already have a pending join request': 'Já tens um pedido de entrada à espera de resposta.',
  'you are already a member of the organization': 'Já és membro da organização.',
  'that email already belongs to a member': 'Esse email já pertence a um membro.',
  'the organization must keep at least one admin':
    'A organização tem de ter pelo menos um administrador.',
  'that account is not a member of the organization': 'Essa conta não é membro da organização.',
  'that account already has that role': 'Essa conta já tem esse papel.',

  'name must not be empty': 'Escreve um nome.',
  'role must be member or admin': 'Escolhe o papel de membro ou de administrador.',
  'email must not be empty': 'Escreve um email.',
  'title must not be empty': 'Escreve um título.',
  'minimum participants must be greater than zero':
    'O mínimo de participantes tem de ser maior que zero.',
  'maximum participants must be greater than zero':
    'O máximo de participantes tem de ser maior que zero.',
  'minimum duration must be greater than zero': 'A duração mínima tem de ser maior que zero.',
  'maximum duration must be greater than zero': 'A duração máxima tem de ser maior que zero.',
  'minimum participants must not exceed maximum participants':
    'O mínimo de participantes não pode ser maior que o máximo.',
  'minimum duration must not exceed maximum duration':
    'A duração mínima não pode ser maior que a máxima.',
  'set both minimum and maximum participants, or neither':
    'Preenche o mínimo e o máximo de participantes, ou nenhum.',
  'set both minimum and maximum duration, or neither':
    'Preenche a duração mínima e a máxima, ou nenhuma.',
  'participants and duration are required unless the game is a variant':
    'Preenche os participantes e a duração.',
  'publish state must be draft or published': 'O estado do jogo tem de ser rascunho ou publicado.',
  'unknown block type': 'Esse tipo de secção não existe.',
  'position must not be negative': 'A posição não pode ser negativa.',
  'a material requirement must resolve to at least one item':
    'Cada material tem de ter pelo menos uma unidade.',
  'quantity per participant must not be negative':
    'A quantidade por participante não pode ser negativa.',
  'this game is marked as needing no materials':
    'Este jogo está marcado como sem material. Desmarca essa opção antes de juntar material.',
  'a game cannot inspire itself': 'Um jogo não se pode inspirar em si próprio.',
  'a game must have at least one author': 'Um jogo tem de ter pelo menos uma pessoa autora.',
  'unknown author': 'Essa pessoa autora não existe.',
  'the original game does not exist, is itself a variant, or is not published':
    'O jogo original não existe, é ele próprio uma variação ou não está publicado.',
  'unknown category family': 'Essa família de etiquetas não existe.',
  'unknown game': 'Esse jogo não existe.',
  'unknown category': 'Essa etiqueta não existe.',
  'unknown location': 'Esse local não existe.',
  'unknown inspiration game': 'O jogo de inspiração não existe.',
  'unknown material': 'Esse material não existe.',
  'this game is marked as needing no materials; unset no_materials before adding any':
    'Este jogo está marcado como sem material. Desmarca essa opção antes de juntar material.',
  'unknown inviting user': 'A pessoa que convidou não existe.',
  'unknown invite accepting user': 'A pessoa que aceitou o convite não existe.',
  'unknown invite revoking user': 'A pessoa que revogou o convite não existe.',
  'unknown requesting user': 'A pessoa que pediu para entrar não existe.',

  'that family still has categories': 'Esta família ainda tem etiquetas. Remove-as primeiro.',
  'that user still has games': 'Esta pessoa ainda tem jogos.',
  "this game has variants; a variant's original must stay published":
    'Este jogo tem variações, por isso tem de continuar publicado.',
  'that category is still used by a game': 'Esta etiqueta ainda é usada por um jogo.',
  'that location is still used by a game': 'Este local ainda é usado por um jogo.',
  'that material is still used by a game': 'Este material ainda é usado por um jogo.',
  'this game still lists materials; remove them before marking it as needing no materials':
    'Este jogo ainda tem material. Remove-o antes de marcar o jogo como sem material.',

  'email and password are required': 'Escreve o email e a palavra-passe.',
  'name, email and password are required': 'Escreve o nome, o email e a palavra-passe.',
  'current_password and new_password are required': 'Escreve a palavra-passe atual e a nova.',
  'token, name and password are required': 'Escreve o nome e a palavra-passe.',
  'token is required': 'Falta o código do convite. Abre outra vez a ligação que recebeste.',
  'email is required': 'Escreve um email.',
  'email is not a valid address': 'Escreve um email válido.',
  'title is required': 'Escreve um título.',
  'name is required': 'Escreve um nome.',
  'text is required': 'Cola o texto do jogo.',
  'title must not be null': 'Escreve um título.',
  'description must not be null': 'Escreve a descrição.',
  'no_materials must not be null': 'Indica se o jogo precisa de material.',
  'blocks must be an array': 'As secções não estão no formato certo. Recarrega a página.',
  'categories must be an array': 'As etiquetas não estão no formato certo. Recarrega a página.',
  'locations must be an array': 'Os locais não estão no formato certo. Recarrega a página.',
  'materials must be an array': 'O material não está no formato certo. Recarrega a página.',

  'malformed game id': 'Essa ligação de jogo não é válida.',
  'malformed invitation id': 'Essa ligação de convite não é válida.',
  'malformed join request id': 'Essa ligação de pedido não é válida.',
  'malformed user id': 'Essa ligação de pessoa não é válida.',
  'body must not be null': 'Faltam dados no pedido. Recarrega a página.',
  'body must contain a single JSON value': 'Os dados enviados não são válidos. Recarrega a página.',
  'body contains malformed JSON': 'Os dados enviados não são válidos. Recarrega a página.',
  'body must not be empty': 'Faltam dados no pedido. Recarrega a página.',
}

const patterns: [RegExp, (m: RegExpMatchArray) => string][] = [
  [
    /^title must not be longer than (\d+) characters$/,
    (m) => `O título não pode ter mais de ${m[1]} caracteres.`,
  ],
  [
    /^name must not be longer than (\d+) characters$/,
    (m) => `O nome não pode ter mais de ${m[1]} caracteres.`,
  ],
  [
    /^email must not be longer than (\d+) characters$/,
    (m) => `O email não pode ter mais de ${m[1]} caracteres.`,
  ],
  [
    /^password must be at least (\d+) characters$/,
    (m) => `A palavra-passe tem de ter pelo menos ${m[1]} caracteres.`,
  ],
  [
    /^password must not be longer than (\d+) characters$/,
    (m) => `A palavra-passe não pode ter mais de ${m[1]} caracteres.`,
  ],
  [
    /^message must not be longer than (\d+) characters$/,
    (m) => `A mensagem não pode ter mais de ${m[1]} caracteres.`,
  ],
  [
    /^text must not be longer than (\d+) characters$/,
    (m) => `O texto não pode ter mais de ${m[1]} caracteres.`,
  ],
  [/^body must not be larger than \d+ bytes$/, () => 'O pedido é demasiado grande.'],
  [/^body contains .+/, () => 'Os dados enviados não são válidos. Recarrega a página.'],
  [/^blocks\[\d+\]\.type must be one of /, () => 'Uma das secções tem um tipo que não existe.'],
  [/^blocks\[\d+\]\.id/, () => 'Uma das secções não é válida. Recarrega a página.'],
  [
    /^(categories|locations)\[\d+\] /,
    () => 'Uma das etiquetas ou um dos locais não é válido. Recarrega a página.',
  ],
  [/^materials\[\d+\]\.id /, () => 'Um dos materiais não é válido. Recarrega a página.'],
  [
    /^materials\[\d+\]\.quantity_base /,
    () => 'A quantidade base de um material não pode ser negativa.',
  ],
  [
    /^materials\[\d+\]\.quantity_per_participant /,
    () => 'A quantidade por participante de um material não pode ser negativa.',
  ],
  [/^materials\[\d+\] must resolve/, () => 'Cada material tem de ter pelo menos uma unidade.'],
  [/^unknown block: /, () => 'Uma das secções já não existe. Recarrega a página.'],
  [
    /^unknown (categories|locations|materials|authors|inspirations|category|location|material|author|inspiration)\b/,
    () => 'Alguma das escolhas já não existe. Recarrega a página.',
  ],
  [
    /^(category|location|query|sort|cursor|limit|duration|participants|no_materials): /,
    () => 'Os filtros não são válidos. Limpa os filtros e tenta outra vez.',
  ],
]

const byStatus: Record<number, string> = {
  400: 'O pedido não é válido. Recarrega a página e tenta outra vez.',
  401: 'Entra na tua conta para continuar.',
  403: 'Não tens permissão para fazer isto.',
  404: 'Não encontrámos o que procuras.',
  409: 'Isto entra em conflito com o que já existe. Recarrega a página.',
  422: 'Confirma os dados e tenta outra vez.',
  429: 'Demasiadas tentativas. Tenta daqui a pouco.',
}

export function apiMessage(error: ApiError): string {
  if (error.status === 429) return rateLimitMessage(error)
  const known = exact[error.message]
  if (known) return known
  for (const [pattern, build] of patterns) {
    const match = error.message.match(pattern)
    if (match) return build(match)
  }
  if (error.status >= 500) return 'Algo correu mal no servidor. Tenta outra vez.'
  return byStatus[error.status] ?? 'Não foi possível concluir. Tenta outra vez.'
}

export function describeError(error: unknown, known: Record<number, string> = {}): string {
  if (error instanceof ApiError) {
    if (error.status === 429) return rateLimitMessage(error)
    const text = known[error.status]
    if (text) return text
    return apiMessage(error)
  }
  return 'Não foi possível ligar ao servidor. Tenta outra vez.'
}
