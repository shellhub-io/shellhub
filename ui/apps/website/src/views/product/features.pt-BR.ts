import type { TextOf } from "@/lib/overlay";
import type { FeatureGroup, product } from "./features";

/**
 * productText is the product page's copy in Brazilian Portuguese: every string of product and
 * featureGroups, in the same order. Slugs, icons, art and layout stay in features.ts.
 */
export const productText: {
  product: TextOf<typeof product>;
  groups: TextOf<FeatureGroup[]>;
} = {
  product: {
    title: "Um gateway SSH para dispositivos que você não alcança diretamente.",
    lead: "Cada dispositivo roda um agent pequeno que conecta para fora até o ShellHub. O seu time conecta no ShellHub com as ferramentas que já usa, e cada sessão é decidida por identidade e política, e fica registrada.",
    closing: {
      title:
        "Tudo o que o seu time precisa para alcançar a frota, num só gateway.",
      lead: "Comece grátis no Cloud, com três dispositivos. Ou rode você mesmo a edição Community open source.",
    },
  },
  groups: [
    {
      name: "Conectar",
      menu: "SSH, terminal web, portas e URLs, em qualquer plataforma",
      section: {
        eyebrow: "Conectar",
        title: "Alcance o dispositivo do jeito que você já trabalha.",
        lead: "O agent conecta para fora e mantém uma conexão aberta. Nenhuma porta fica aberta no dispositivo, estar na rede dele não dá acesso a nada, e todo caminho de entrada passa por essa conexão.",
        cards: [
          {
            title: "SSH nativo",
            body: "Cada dispositivo responde em login@namespace.dispositivo@servidor. OpenSSH, PuTTY, scp e sftp funcionam sem instalar nada no notebook.",
          },
          {
            title: "Terminal web",
            body: "Um shell no dispositivo pelo console, sem cliente SSH na máquina à sua frente.",
          },
          {
            title: "Encaminhamento de portas",
            body: "ssh -L e ssh -D alcançam qualquer host e porta que o dispositivo alcança. A direção reversa é recusada.",
          },
          {
            title: "Web endpoints",
            body: "Uma URL para um serviço web no dispositivo ou na rede dele, com a validade que você definir. Cloud e Enterprise.",
          },
          {
            title: "Roda nos seus dispositivos",
            body: "Um binário estático em x86 e ARM, até as placas Raspberry Pi mais antigas. Coloque na imagem com Yocto ou Buildroot, rode em Docker ou Podman, como serviço systemd ou snap, ou no Windows pelo WSL 2.",
          },
        ],
      },
    },
    {
      name: "Controlar",
      menu: "Acesso zero trust por identidade, política e login",
      section: {
        eyebrow: "Controlar",
        title: "Decida quem entra, antes de chegar ao dispositivo.",
        lead: "Zero trust desde o primeiro login. O acesso é negado por padrão, cada login nomeia uma pessoa ou uma API key, e uma política precisa permitir.",
        cards: [
          {
            title: "Identidades SSH",
            body: "Cada chave pertence a um membro ou a uma API key. Na primeira vez que uma chave conecta, o terminal dá ao dono um link para adicioná-la às identidades dele. Revogue num lugar só.",
          },
          {
            title: "Políticas de acesso",
            body: "Uma política diz quem, quais dispositivos por tag, quais logins unix, de quais endereços, e se pede um login novo antes. Uma política numa tag cobre todo dispositivo que a leva, inclusive os registrados amanhã, e uma negação vence qualquer permissão.",
          },
          {
            title: "Single sign-on e MFA",
            body: "Single sign-on SAML no Enterprise, e autenticação multifator TOTP no Cloud e no Enterprise.",
          },
          {
            title: "Um namespace por cliente",
            body: "Mantenha cada cliente, ou cada linha de produto, num namespace próprio, com os seus membros, políticas e chaves. Nada passa de um para o outro, e os papéis vão de observer, que só lê, até owner.",
          },
        ],
      },
    },
    {
      name: "Registrar",
      menu: "Cada sessão registrada, gravada no servidor",
      section: {
        eyebrow: "Registrar",
        title: "Saiba o que aconteceu em cada dispositivo.",
        cards: [
          {
            title: "Gravação de sessões",
            body: "O ShellHub grava o terminal inteiro de cada sessão SSH interativa: o que foi digitado, o que voltou, e quando. Disponível no Cloud e no Enterprise.",
            facts: [
              "Quem grava é o servidor, e cada namespace pode desligar.",
              "Reproduza no console.",
              "Só membros cujo papel tem a permissão de replay conseguem assistir.",
              "Baixe o arquivo asciinema e reproduza com a CLI do asciinema.",
            ],
          },
          {
            title: "Histórico de sessões",
            body: "Cada login fica registrado: quem conectou, como qual pessoa ou API key, em qual dispositivo, de onde, quando, e por quanto tempo.",
          },
          {
            title: "Eventos da sessão",
            body: "Cada sessão guarda uma linha do tempo do que aconteceu: a conexão e de onde ela veio, o login, o terminal e o shell que ela abriu, e o encerramento. A linha do tempo continua depois que a sessão termina.",
          },
        ],
      },
    },
    {
      name: "Automatizar",
      menu: "MCP para agentes de IA, a API, Ansible e CI",
      section: {
        eyebrow: "Automatizar",
        title: "Opere a frota sem uma pessoa no meio.",
        lead: "Inventário e acesso funcionam pelas mesmas regras que o seu time usa.",
        cards: [
          {
            title: "Servidor MCP",
            body: "Aponte o Claude Code, o Codex, o Cursor ou qualquer cliente MCP para /mcp. O assistente lista dispositivos, lê sessões, renomeia, aceita ou remove dispositivos, com as permissões da API key que você der a ele. Em todas as edições.",
          },
          {
            title: "API REST",
            body: "Dispositivos, tags, políticas, sessões e web endpoints por REST, com uma API key que tem o seu próprio papel e data de expiração. Um passo de CI usa a mesma chave por SSH comum, sob uma política que o limita aos dispositivos que ele deve tocar.",
          },
          {
            title: "Ansible",
            body: "O plugin de inventário shellhub.core lista os dispositivos aceitos e agrupa por tag, então um play roda contra uma tag em vez de uma lista de endereços.",
          },
        ],
      },
    },
  ],
};
