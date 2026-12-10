import type { TextOf } from "@/lib/overlay";
import type { parts } from "./chapters";

/**
 * partsText is the demo's chapter list in Brazilian Portuguese: every part and chapter title and
 * line, in the order of chapters.ts. The videos themselves are narrated in English.
 */
export const partsText: TextOf<typeof parts> = [
  {
    title: "Alcançando os seus dispositivos",
    chapters: [
      {
        title: "Como o gateway funciona",
        body: "Os seus dispositivos conectam para fora até o ShellHub, então cada um tem um caminho até ele, mesmo atrás de NAT ou do firewall de um cliente. Ache um dispositivo e conecte com um cliente SSH comum.",
      },
      {
        title: "Conecte o seu primeiro dispositivo",
        body: "Gere o comando de instalação, rode o agent no dispositivo e aceite no console. O dispositivo fica online em cerca de um minuto.",
      },
      {
        title: "Um tour pelo console",
        body: "O espaço de trabalho em abas para dispositivos, sessões de terminal e gravações, e onde ficam as configurações, a sua conta e as suas preferências.",
      },
      {
        title: "Alcance um serviço atrás do dispositivo",
        body: "Ponha uma interface web ou uma API que roda no dispositivo numa URL, sem abrir porta na rede do dispositivo.",
      },
      {
        title: "Copie arquivos com SCP e SFTP",
        body: "Envie e baixe arquivos com os clientes scp e sftp que você já usa, pelo mesmo gateway.",
      },
    ],
  },
  {
    title: "Quem entra",
    chapters: [
      {
        title: "Identidades SSH",
        body: "Ligue cada chave pública a uma pessoa ou a uma API key, dê uma validade a ela, ou faça ela valer uma vez só para uma automação.",
      },
      {
        title: "Políticas de acesso",
        body: "Decida quem alcança quais dispositivos, de qual IP de origem, e quando pedir autenticação de novo. Uma regra Deny bloqueia o acesso de vez.",
      },
    ],
  },
  {
    title: "O que fica registrado",
    chapters: [
      {
        title: "Grave e reproduza sessões",
        body: "Ligue a gravação num namespace e reproduza qualquer sessão interativa para ver quem fez o quê em qual dispositivo.",
      },
    ],
  },
  {
    title: "Operando uma frota",
    chapters: [
      {
        title: "Gerencie o seu time",
        body: "Adicione pessoas a um namespace com o papel que elas precisam, Administrator, Operator ou Observer, e remova quando saírem.",
      },
      {
        title: "Organize centenas de dispositivos com tags",
        body: "Coloque tags nos dispositivos para achá-los rápido e para limitar o acesso a um grupo deles.",
      },
    ],
  },
];
