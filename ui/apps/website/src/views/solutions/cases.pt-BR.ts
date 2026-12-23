import type { TextOf } from "@/lib/overlay";
import type { cases, fleetConnection, platform, useCasesFaq } from "./cases";

/**
 * casesText is the use cases' copy in Brazilian Portuguese: every string of cases.ts that a reader
 * sees, in the same order. Slugs, icons, layouts, device names and addresses stay in cases.ts.
 */
export const casesText: {
  platform: TextOf<typeof platform>;
  faq: TextOf<typeof useCasesFaq>;
  cases: TextOf<typeof cases>;
  fleetConnection: TextOf<typeof fleetConnection>;
} = {
  platform: {
    title: "Um agent e um servidor por baixo de cada solução.",
    items: [
      {
        title: "Reconecta sozinho",
        body: "O agent reconecta sozinho, esperando até dois minutos entre as tentativas. Um dispositivo aparece online ou offline, com quando foi visto pela última vez.",
      },
      {
        title: "Roda no seu hardware",
        body: "Um binário estático em x86 e ARM. Layers para Yocto e Buildroot, uma imagem de container, um serviço systemd e Windows pelo WSL 2.",
      },
      {
        title: "Uma API para cada operação",
        body: "Dispositivos, tags, políticas, sessões e web endpoints por REST, com uma API key.",
      },
      {
        title: "Cloud ou self-hosted",
        body: "O Cloud sem nada para hospedar, a edição Community grátis nos seus servidores, ou o Enterprise com single sign-on SAML, um console de administração e suporte prioritário.",
      },
    ],
  },
  faq: [
    {
      q: "O que o dispositivo guarda das minhas credenciais?",
      a: "O dispositivo não guarda nenhuma credencial do seu time, só o próprio par de chaves. O ShellHub guarda as chaves SSH públicas do seu time. As suas chaves SSH privadas ficam no seu cliente SSH.",
    },
    {
      q: "Posso adicionar dispositivos que já estão em campo?",
      a: "Sim. O script de instalação põe o agent num dispositivo Linux que já está rodando, e o dispositivo se registra como qualquer outro.",
    },
    {
      q: "O ShellHub é open source?",
      a: "A edição Community é, sob a licença Apache 2.0. O Cloud e o Enterprise acrescentam recursos por cima dela.",
    },
    {
      q: "Funciona com UDP?",
      a: "Não. O SSH encaminha TCP, então um serviço que só fala UDP não é alcançado desse jeito.",
    },
    {
      q: "Quais edições têm web endpoints?",
      a: "O Cloud e o Enterprise. A edição Community alcança os mesmos serviços por encaminhamento de porta SSH.",
    },
  ],
  cases: [
    {
      name: "Conectar frotas de dispositivos",
      menu: "Alcance cada dispositivo que você entregou, sem portas de entrada",
      hero: {
        title:
          "Um dispositivo falha no cliente, e você precisa de um shell nele.",
        lead: "Ache a unidade, abra um shell por SSH ou pelo navegador, e veja quem esteve nela antes de você. Ninguém abre porta, instala VPN ou dirige até o local.",
        art: {
          team: [
            {
              label: "Seu time",
              members: [
                { name: "engenharia" },
                { name: "suporte" },
                { name: "técnico de campo" },
              ],
            },
            {
              label: "Os assistentes de IA dele",
              members: [{}, {}, {}],
            },
          ],
          sites: [
            { label: "Loja 1" },
            { label: "Fábrica" },
            { label: "Depósito" },
          ],
        },
        visual: {
          alt: "O mapa de dispositivos do console do ShellHub, com milhares de dispositivos nas Américas e na Europa",
        },
      },
      points: [
        {
          title: "SSH até o dispositivo pelo nome",
          body: "Os seus engenheiros rodam ssh com o nome do dispositivo, com o cliente, as chaves e a configuração que já usam. O ShellHub verifica a chave e a política antes de a sessão chegar ao dispositivo.",
        },
        {
          title: "Um shell pelo navegador",
          body: "Abra o dispositivo no console e inicie o terminal web, sem instalar nada na máquina à sua frente.",
        },
        {
          title: "O dispositivo, e o que aconteceu por último",
          body: "Busque na lista de dispositivos pelo hostname ou pela tag do cliente, e veja se ele está online e quando foi visto pela última vez.",
        },
      ],
    },
    {
      name: "Alcançar serviços atrás de um dispositivo",
      menu: "Bancos de dados, consoles e controladores na rede do dispositivo",
      hero: {
        art: {
          source: "Seu notebook",
          label: "A rede do dispositivo",
          items: [
            { label: "Banco de dados" },
            { label: "Console web" },
            { label: "Controlador" },
          ],
        },
        title:
          "O serviço que você precisa está numa rede que você não alcança.",
        lead: "O ShellHub encaminha uma porta do seu notebook para qualquer host que o dispositivo alcança, pela conexão do próprio dispositivo. Sem VPN, sem rotas para combinar, sem ligar para o TI do local.",
      },
      points: [
        {
          title: "Uma porta no seu notebook, um serviço do outro lado",
          body: "Rode ssh -L com uma porta local e o host e a porta que o dispositivo alcança. O seu cliente conecta em localhost.",
        },
        {
          title: "O dispositivo como o seu proxy",
          body: "Rode ssh -D e aponte o seu navegador ou a sua ferramenta para o proxy SOCKS que ele abre.",
        },
        {
          title: "O mesmo encaminhamento, aberto por uma chave",
          body: "Um job entra como uma API key, com a sua própria chave SSH, e encaminha as mesmas portas.",
        },
      ],
    },
    {
      name: "Pôr a interface web de um dispositivo numa URL",
      menu: "Um link para qualquer serviço web no dispositivo ou na rede dele",
      hero: {
        art: {
          label: "A rede do dispositivo",
          items: [
            { label: "A interface web" },
            { label: "Uma câmera" },
            { label: "Um controlador" },
          ],
        },
        title: "A interface web do dispositivo só abre na rede do local.",
        lead: "O ShellHub serve ela numa URL que o seu time e o seu backend conseguem abrir, pela conexão que o dispositivo já mantém. Sem redirecionar porta no roteador do local, sem VPN para quem precisa olhar.",
      },
      points: [
        {
          title: "Uma URL pelo console",
          body: "Escolha o dispositivo, informe o endereço e a porta do serviço, e escolha por quanto tempo a URL vale.",
        },
        {
          title: "Uma URL com uma chamada de API",
          body: "O seu backend cria o endpoint com um POST e lê a API do dispositivo pela URL que recebe de volta.",
        },
        {
          title: "Uma URL para cada dispositivo com uma tag",
          body: "Liste os dispositivos por tag e crie um endpoint para cada um.",
        },
      ],
    },
    {
      name: "Conectar agentes de IA à sua frota",
      menu: "Dê ao seu assistente um shell em cada dispositivo que você entregou",
      hero: {
        art: {
          source: "Seu agente de IA",
          sites: [
            { label: "Loja 1" },
            { label: "Loja 2" },
            { label: "Depósito" },
          ],
        },
        title:
          "O seu agente de IA conseguiria consertar o dispositivo, mas não alcança ele.",
        lead: "O ShellHub dá ao assistente um shell em cada dispositivo que você entregou, atrás de qualquer firewall, como uma API key com uma política. Ele se orienta pelo mapa da frota que o ShellHub serve por MCP.",
      },
      points: [
        {
          title: "Quais dispositivos, em que estado, quem esteve lá",
          body: "Por MCP o assistente lista dispositivos por status, lê os detalhes de um dispositivo e percorre o histórico de sessões.",
        },
        {
          title: "Um shell, como a chave, sob uma política",
          body: "O assistente abre uma sessão SSH como a API key, com uma chave SSH que a API key tem, e lê os logs, reinicia o serviço, confere o resultado.",
        },
        {
          title: "A mesma correção, em cada dispositivo com a tag",
          body: "O que funcionou num dispositivo, o assistente repete nos outros: lista os dispositivos pela tag e abre uma sessão em cada um.",
        },
      ],
    },
    {
      name: "Alcançar o seu homelab",
      menu: "As suas máquinas em casa, de qualquer lugar",
      hero: {
        art: {
          source: "Você, longe de casa",
          label: "A sua rede de casa",
          items: [
            { label: "O NAS" },
            { label: "Casa inteligente" },
            { label: "O roteador" },
          ],
        },
        title: "O seu homelab está atrás de CGNAT, e você não está em casa.",
        lead: "O ShellHub alcança o Pi no armário e o NAS do lado dele por SSH comum ou pelo navegador. Nada para abrir no roteador, sem DNS dinâmico, sem VPN para manter rodando.",
      },
      points: [
        {
          title: "Um shell em qualquer navegador",
          body: "Abra o console, escolha a máquina e abra o terminal web. A máquina à sua frente não precisa de cliente SSH.",
        },
        {
          title: "SSH comum, pelo nome",
          body: "ssh na máquina pelo nome dela, com o cliente e as chaves que você já usa. scp e sftp funcionam do mesmo jeito.",
        },
        {
          title: "O NAS, através do Pi",
          body: "ssh -L encaminha uma porta até o NAS, e ssh -D transforma a sessão num proxy para o seu navegador.",
        },
      ],
    },
  ],
  fleetConnection: {
    title: "Cada dispositivo mantém uma conexão de saída com o ShellHub.",
    lead: "O agent conecta para fora na porta 443 e mantém essa conexão aberta. O seu time, o seu backend e os seus pipelines conectam no ShellHub, e o ShellHub leva cada sessão até o dispositivo.",
    diagram: {
      from: [
        { label: "ana, operadora" },
        { label: "Seu backend ou pipeline", sub: "pela API, como uma chave" },
      ],
      gateway: { sub: "identidade · política · registro" },
      site: {
        label: "A rede do dispositivo",
        edge: "NAT, sem entrada",
        agent: { sub: "roda o agent, conecta para fora na 443" },
        targets: [
          { label: "um shell", sub: "login ana, por política" },
          { sub: "a interface web dele, numa URL" },
          { sub: "uma porta na rede dele" },
        ],
      },
    },
  },
};
