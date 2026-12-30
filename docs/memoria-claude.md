# Memória do projeto MeuDesk

Pedido (29/12/2026): acesso remoto próprio, do zero, com servidor no PC do usuário (wellpc),
para o Claude configurar um notebook depois da formatação. No mesmo dia: deixar profissional (v2) e acesso pela internet (v2.1).

## Decisões
- Go, só biblioteca padrão; um único exe. Com `conexao.json` ao lado = controlado; sem = servidor.
- Computador -> PC: TLS 1.3 na porta 47800, certificado próprio conferido pela digital + chave de 256 bits.
- Se o endereço salvo falhar, o computador procura o PC por UDP na mesma porta (só acha o endereço; a conferência é a mesma).
- Painel só em 127.0.0.1:47801, com checagem de Host, Origin e cabeçalho X-MeuDesk.
- Tela: GDI/BitBlt, só os blocos de 128 px que mudaram, em JPEG; próximo quadro só após o "ok" do painel.
- Janela nativa Win32 (janela.go), sem console. Sempre visível no computador controlado; não inicia com o Windows.
- Arquivos: só do PC para o computador, com a tela aberta; salvos em Downloads\MeuDesk, nunca executados.
- `versaoProto` precisa ser igual nos dois lados; mudar quando o protocolo mudar.

## Testado (Wine, dois Windows simulados)
Conexão, imagem, clique, arraste, acentos, atalhos, arquivos (60 MB com hash igual, cancelamento),
duas abas, queda e reconexão. Busca UDP testada só em Linux (o Wine não suporta).

## Ainda não testado
Windows real, dois monitores, escala de tela acima de 100%.

## Limites
Só rede local, sem som, sem UAC/tela de bloqueio, exe sem assinatura digital (SmartScreen avisa).

## Internet (v2.1)
- Escolha do usuário: Tailscale (VPN), sem servidor nem abrir porta.
- `enderecos()` inclui a faixa 100.64.0.0/10 (Tailscale) no conexao.json; conexão tenta todos os endereços em paralelo (o da internet ganha).
- Painel mostra se o Tailscale está ativo e o endereço do PC. Fallback: enderecos-extras.txt na pasta do PC.
- Não precisou mexer no protocolo: a VPN entrega o pacote e o TLS+chave seguem iguais.

## Ideias
Acesso de fora de casa via VPN, baixar arquivos do outro computador, assinatura digital.

## Repositório (30/12/2026)
- Público, a pedido do usuário: https://github.com/wellingtonsantamaria889-dev/meudesk
- Só o código. Nunca publicar `dados/`, `levar-para-o-notebook/` nem `conexao.json`: contêm a chave de acesso (já no .gitignore).
- O primeiro envio foi um retrato do código, sem o histórico local do wellpc.
- Próximo uso: entrar no notebook que está em conserto, instalar o Otimizador PC (repo otimizador-pc-download, v1.3.1) e ver por que só um dos dois pentes de memória funciona.
