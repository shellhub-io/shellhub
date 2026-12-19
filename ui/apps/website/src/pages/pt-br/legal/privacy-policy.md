---
layout: ../../../layouts/Legal.astro
title: "Política de Privacidade | ShellHub"
description: "Quais dados pessoais o ShellHub coleta nos sites e no ShellHub Cloud, por quê, com quem compartilha, por quanto tempo guarda e seus direitos pela LGPD."
lang: pt-BR
---

# Política de Privacidade do ShellHub

Última atualização: 14 de dezembro de 2026. Also available in [English](/legal/privacy-policy).

Esta política explica quais dados pessoais a O.S. Systems Software LTDA ("ShellHub", "nós") coleta
pelo site shellhub.io, pela documentação em docs.shellhub.io e pelo serviço hospedado ShellHub Cloud
em cloud.shellhub.io, o que fazemos com eles e quais direitos você tem sobre eles.

## 1. Quem somos

O.S. Systems Software LTDA, CNPJ 08.682.040/0001-72, Av. Domingos José de Almeida, 1146, Loja 01,
Andar 02, Areal, Pelotas, RS, 96085-470, Brasil.

Para qualquer assunto sobre seus dados pessoais, escreva para
[contact@shellhub.io](mailto:contact@shellhub.io). Esse endereço é o nosso canal de comunicação com
os titulares, nos termos da Lei Geral de Proteção de Dados (LGPD). Como agente de tratamento de
pequeno porte, nos termos da Resolução CD/ANPD nº 2/2022, não indicamos encarregado pelo tratamento
de dados pessoais (art. 11).

## 2. Quando somos controladores e quando somos operadores

- Somos **controladores** dos dados descritos nesta política: dados de quem visita nossos sites, de
  quem entra em contato conosco e de quem tem conta no ShellHub Cloud, incluindo a cobrança.
- Somos **operadores** dos dados que nossos clientes colocam no ShellHub Cloud: informações de
  dispositivos, metadados de sessão, gravações de sessão, chaves e o restante do conteúdo de um
  namespace. O cliente dono do namespace decide como esses dados são usados, e o nosso Acordo de
  Tratamento de Dados ([shellhub.io/pt-br/legal/dpa](/pt-br/legal/dpa)) rege como os tratamos. Se
  você é, por exemplo, um funcionário cujas sessões um cliente grava, procure primeiro esse cliente.

Servidores ShellHub que você instala na sua própria infraestrutura não nos enviam dados pessoais.
Enviam apenas as estatísticas de uso descritas na seção 3.6, e um administrador pode desligá-las.

## 3. O que coletamos

### 3.1 Visitantes dos sites

- **Dados de conexão.** Nossos sites são servidos pela Cloudflare, que trata seu endereço IP, seu
  navegador e as páginas que você acessa para entregá-las e protegê-las contra abuso.
- **Analytics e medição de anúncios, só com seu consentimento.** O aviso de cookies pede cada
  finalidade separadamente. Com Analytics ligado, o Google Tag Manager carrega o Google Analytics,
  que registra as páginas que você visita, como chegou até elas e um identificador pseudônimo. Com
  Medição de anúncios ligada, ele carrega as tags de anúncio do Google Ads, da LinkedIn e do Reddit,
  que registram se uma visita vinda de um anúncio nosso levou a um pedido de demonstração ou a um
  clique para se cadastrar no ShellHub Cloud, e, quando você envia o formulário de demonstração,
  esses serviços recebem um hash SHA-256 do seu e-mail, nunca o endereço em si, para associar o
  pedido a uma conta deles. O Google Tag Manager informa a cada tag quais finalidades você
  permitiu, pelo Modo de Consentimento do Google. Se você recusar ou não escolher, nada disso
  carrega. As
  páginas de cadastro do ShellHub Cloud em cloud.shellhub.io, e a página de login quando entrar
  com um provedor de identidade cria a sua conta, carregam as mesmas tags, conforme a
  escolha que você fez em shellhub.io ou, se não fez nenhuma, depois do mesmo aviso, e avisam a
  elas quando uma conta é criada. Depois de carregadas, elas continuam rodando naquela aba do
  navegador até o fim da visita, inclusive depois que você entra; abrir o console numa nova
  visita não carrega nenhuma delas. Você pode mudar sua
  escolha a qualquer momento pelo link Configurações de cookies no rodapé de todas as páginas de shellhub.io. Retirar o
  consentimento não afeta o que já foi coletado.
- **Registro da sua escolha de cookies.** Quando você escolhe no aviso, e a cada vez que muda a
  escolha, guardamos um identificador aleatório que o aviso dá ao seu navegador, as finalidades que
  você aceitou, a versão do aviso, o idioma e o caminho da página, e o horário. O registro não tem
  endereço IP nem nada mais que identifique você. Guardamos para comprovar o consentimento com base
  no qual agimos.
- **Vídeos incorporados.** A página com os vídeos de demonstração os incorpora de
  youtube-nocookie.com. Seu navegador se conecta ao YouTube quando essa página abre, e o YouTube
  recebe seu endereço IP.

### 3.2 Quem entra em contato conosco

- **Pedidos de demonstração e contato comercial.** O formulário em [shellhub.io/demo](/demo) coleta
  seu nome, e-mail de trabalho, empresa, site, tamanho da frota, como você pretende rodar o ShellHub
  e sua mensagem. Usamos esses dados para responder e preparar a conversa. Para prepará-la, usamos um
  serviço de IA (Anthropic) que resume informações públicas sobre a sua empresa.
- **Chat.** O chat dos nossos sites e do console guarda as mensagens que você envia e, quando você
  está logado no console, seu nome, e-mail e namespace, para que possamos responder. Em
  shellhub.io o chat só carrega depois que você liga Chat de suporte no aviso de cookies.
- **E-mail.** Quando você nos escreve, guardamos as mensagens para responder e dar continuidade.

### 3.3 Titulares de conta no ShellHub Cloud

- **Conta.** Seu nome, nome de usuário, e-mail, e-mail de recuperação opcional, um hash irreversível
  da sua senha, suas configurações de autenticação multifator, a data do último login e se você quer
  receber novidades do produto por e-mail.
- **Login com Google ou GitHub.** Quando você entra com Google ou GitHub, recebemos seu nome e
  e-mail e guardamos o identificador da sua conta no provedor. Só aceitamos o login se o provedor
  tiver verificado esse e-mail. Usamos o identificador só para fazer seu login. Numa conta criada
  pelo provedor, o nome e o e-mail passam a ser os da conta, e cada login os atualiza para os que o
  provedor envia. Entrar numa conta existente adiciona o identificador e mantém o nome e o e-mail
  dela. Não recebemos sua senha e não acessamos mais nada na sua conta do Google ou do GitHub.
- **Cobrança.** Quando você assina um plano, a Stripe recebe seu nome, e-mail e um identificador do
  seu namespace, e coleta os dados do cartão diretamente. Não guardamos números de cartão.
- **Questionário de boas-vindas.** Quando você começa a usar o console, podemos perguntar sobre o seu
  caso de uso. Os dados de contato nesse questionário são opcionais, e você pode responder de forma
  anônima.
- **Registros de acesso.** Os registros de acesso que a lei brasileira exige dos provedores de
  aplicação: endereço IP, porta de origem, data e hora de cada uso do serviço (Marco Civil da Internet, art. 15,
  e Decreto 8.771/2016, art. 15-A).

Os dados de conta e de cobrança são necessários para prestar o ShellHub Cloud. Sem eles não
conseguimos abrir uma conta nem uma assinatura. Todo o resto desta seção é opcional.

### 3.4 Dados nos seus namespaces

Como operadores dos nossos clientes (seção 2), o ShellHub Cloud guarda:

- dispositivos: nome, endereço MAC, chave pública, sistema operacional, versão do agent, endereço IP
  e uma localização aproximada derivada dele;
- sessões: o usuário SSH, o endereço IP de origem, a localização aproximada e os horários de início
  e fim;
- gravações de sessão, se o dono do namespace ativou a gravação: tudo o que aparece no terminal
  durante a sessão;
- chaves públicas, hashes de chaves de API, regras de firewall, membros e convites.

As localizações aproximadas vêm de uma base de GeoIP que nós mesmos hospedamos. Nenhum endereço IP é
enviado a terceiros para isso.

### 3.5 E-mails do serviço

Enviamos os e-mails do serviço (confirmação de conta, redefinição de senha, convites, avisos de
cobrança) pela SendGrid. Novidades do produto só são enviadas se você optou por recebê-las, e você
pode cancelar a qualquer momento.

### 3.6 Estatísticas de uso

Os servidores ShellHub, os nossos e os que você mesmo instala, enviam ao nosso coletor em
telemetry.shellhub.io um evento quando iniciam e um sinal de atividade uma vez por dia. Os eventos
trazem um identificador aleatório da instância, a edição, a versão, o sistema operacional e a
arquitetura, e contagens como o número de usuários, namespaces, dispositivos e sessões. O ShellHub
Cloud também envia contagens por namespace, sob uma chave obtida pelo hash do identificador do
namespace com um segredo que o coletor não tem. Os eventos não contêm endereços IP, hostnames,
domínios, e-mails, nomes de usuário, nomes de namespaces ou de dispositivos, conteúdo de sessões nem
comandos, e o coletor descarta o endereço de origem de cada requisição antes de guardar qualquer
coisa.

A lista completa de campos, o prazo de guarda e como desligar estão na documentação, em
[docs.shellhub.io/selfhosted/telemetry](https://docs.shellhub.io/selfhosted/telemetry). Em
qualquer servidor ShellHub que você rode, definir `SHELLHUB_TELEMETRY=false` desliga tudo.

## 4. Para que usamos e com qual base legal

| Finalidade                                                     | Base legal (LGPD art. 7º; GDPR art. 6)                                           |
| -------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| Operar o ShellHub Cloud, sua conta e sua assinatura            | Execução de contrato                                                             |
| Responder pedidos de demonstração, contato comercial e suporte | Procedimentos preliminares a pedido do titular                                   |
| Pesquisar sua empresa antes de uma demonstração                | Legítimo interesse: preparar uma demonstração adequada ao seu caso               |
| Analytics do site e medição de anúncios                        | Consentimento                                                                    |
| Chat de suporte em shellhub.io                                 | Consentimento                                                                    |
| Guardar o registro da sua escolha de cookies                   | Exercício regular de direitos: comprovar o consentimento com base no qual agimos |
| Novidades do produto por e-mail                                | Consentimento                                                                    |
| Proteger o Serviço contra abuso e ataques                      | Legítimo interesse: manter o Serviço e seus usuários seguros                     |
| Melhorar o produto com estatísticas agregadas de uso           | Legítimo interesse: decidir o que construir e manter                             |
| Guardar registros de acesso, notas fiscais e registros fiscais | Cumprimento de obrigação legal                                                   |

Você pode se opor a qualquer momento ao tratamento baseado em legítimo interesse (seção 9). Não
vendemos dados pessoais e não os usamos para decisões automatizadas com efeitos jurídicos sobre você.

## 5. Com quem compartilhamos

Hospedamos a maior parte dos nossos sistemas nós mesmos, incluindo o chat de suporte (Chatwoot), os
formulários (Formbricks), a automação (n8n) e as estatísticas de uso.

Estes fornecedores tratam dados pessoais seguindo nossas instruções:

| Fornecedor      | Para quê                                                                  | Onde                     |
| --------------- | ------------------------------------------------------------------------- | ------------------------ |
| Hetzner Online  | Servidores que rodam o ShellHub Cloud e nossas ferramentas hospedadas     | Estados Unidos (Ashburn) |
| Cloudflare      | Hospedagem dos sites, DNS, armazenamento de gravações de sessão e backups | Rede global              |
| Stripe          | Pagamentos e assinaturas                                                  | Estados Unidos           |
| Twilio SendGrid | Envio de e-mails                                                          | Estados Unidos           |
| Anthropic       | Resumir informações públicas sobre empresas que pedem demonstração        | Estados Unidos           |

Estes serviços recebem dados quando você usa um recurso que depende deles, segundo as próprias
políticas de privacidade:

| Serviço                 | Quando                                                  | Onde                             |
| ----------------------- | ------------------------------------------------------- | -------------------------------- |
| Google (Analytics, Ads) | Depois que você aceita os cookies nos nossos sites      | Estados Unidos                   |
| LinkedIn                | Depois que você aceita os cookies nos nossos sites      | Estados Unidos e Irlanda         |
| Reddit                  | Depois que você aceita os cookies nos nossos sites      | Estados Unidos                   |
| Google (YouTube)        | Quando você abre a página com os vídeos de demonstração | Estados Unidos                   |
| Google Fonts            | Quando o console ou nossos e-mails carregam fontes      | Estados Unidos                   |
| OpenFreeMap             | Quando você abre o mapa de dispositivos no console      | Rede de distribuição de conteúdo |
| Login com Google        | Quando você entra no ShellHub Cloud com o Google        | Estados Unidos                   |
| GitHub                  | Quando você entra no ShellHub Cloud com o GitHub        | Estados Unidos                   |

Também divulgamos dados pessoais quando a lei ou uma ordem judicial exige, e a um sucessor em caso de
venda ou fusão do nosso negócio.

## 6. Transferência internacional

Transferimos dados pessoais para fora do Brasil da seguinte forma:

- **Destino:** principalmente os Estados Unidos, onde ficam nossos servidores (Hetzner, em Ashburn)
  e os fornecedores da seção 5. A Cloudflare opera uma rede global.
- **Finalidade:** prestar o ShellHub Cloud, hospedar nossos sites, processar pagamentos, enviar
  e-mails e preparar demonstrações, como descrito nas seções 3 e 4.
- **Forma:** pelos fornecedores da seção 5, com criptografia em trânsito.
- **Duração:** pelos prazos da seção 7.
- **Fundamento:** a transferência é necessária para executar o contrato com você ou os procedimentos
  preliminares que você pediu (LGPD, art. 33, IX) e, quando o fornecedor as oferece, segue as
  cláusulas-padrão contratuais aprovadas pela ANPD (Resolução CD/ANPD nº 19/2024).

Para dados de pessoas na União Europeia, nossos fornecedores nos Estados Unidos são certificados no
EU-US Data Privacy Framework ou estão vinculados às cláusulas contratuais padrão da União Europeia. A
União Europeia reconhece que o Brasil oferece proteção adequada, então transferências da União
Europeia para nós não precisam de outra salvaguarda.

## 7. Por quanto tempo guardamos

| Dados                                          | Prazo                                                                                                    |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| Dados da conta                                 | Enquanto a conta existir; depois são apagados, exceto os registros abaixo que a lei nos obriga a guardar |
| Dados de um namespace                          | Enquanto o namespace existir                                                                             |
| Gravações de sessão                            | Até o namespace ser apagado e, no máximo, 365 dias depois da sessão                                      |
| Registros de acesso                            | No mínimo 6 meses, como exige o Marco Civil da Internet; depois são apagados                             |
| Registros de cobrança e fiscais                | 5 anos, como exige a legislação tributária brasileira                                                    |
| Pedidos de demonstração e conversas comerciais | Pelo tempo necessário para responder e dar continuidade à conversa, ou até você pedir a exclusão         |
| Registros de escolhas de cookies               | 5 anos a partir da escolha, como prova do consentimento; depois são apagados                             |
| Estatísticas de uso                            | 365 dias por evento; depois, só totais mensais sem o identificador da instância                          |
| Backups                                        | 30 dias; depois cada backup é apagado                                                                    |

## 8. Cookies e armazenamento local

| Nome                                     | Definido por                 | Finalidade                                                                        | Quando                                 |
| ---------------------------------------- | ---------------------------- | --------------------------------------------------------------------------------- | -------------------------------------- |
| `shellhub-consent` (armazenamento local) | shellhub.io                  | Lembra sua escolha no aviso de cookies, por até um ano                            | Sempre                                 |
| `shellhub-locale` (armazenamento local)  | shellhub.io                  | Lembra o idioma que você escolheu                                                 | Quando você troca de idioma            |
| `cookie-consent` (armazenamento local)   | cloud.shellhub.io            | Lembra sua escolha no aviso de cookies                                            | Sempre                                 |
| `_ga`, `_ga_*`                           | Google Analytics             | Analytics do site                                                                 | Só com Analytics ligado                |
| `_gcl_au`                                | Google Ads                   | Medição de anúncios                                                               | Só com Medição de anúncios ligada      |
| `li_fat_id`, `lidc`, `bcookie`           | LinkedIn                     | Medição de anúncios                                                               | Só com Medição de anúncios ligada      |
| `_rdt_uuid`                              | Reddit                       | Medição de anúncios                                                               | Só com Medição de anúncios ligada      |
| `cw_conversation`, `cw_user_*`           | Chatwoot (hospedado por nós) | Mantém sua conversa no chat                                                       | Só com Chat de suporte ligado          |
| Sessão do console (armazenamento local)  | cloud.shellhub.io            | Mantém você logado                                                                | Quando você faz login                  |
| `__Host-shellhub_sso_browser`            | cloud.shellhub.io            | Liga um login com Google ou GitHub ao navegador que o começou, por até 20 minutos | Quando você entra com Google ou GitHub |

As páginas de cadastro do ShellHub Cloud em cloud.shellhub.io, e a página de login quando entrar
com um provedor de identidade cria a sua conta, gravam os mesmos cookies de analytics
e de anúncios, na mesma condição. Você também pode bloquear ou apagar cookies nas configurações do
seu navegador.

## 9. Seus direitos

Pela LGPD (art. 18) e, quando se aplicar a você, pela GDPR, você pode nos pedir para:

- confirmar se tratamos seus dados e dar acesso a eles;
- corrigir dados incompletos, inexatos ou desatualizados;
- anonimizar, bloquear ou eliminar dados desnecessários, excessivos ou tratados em desconformidade
  com a lei;
- limitar o tratamento enquanto verificamos um pedido seu;
- entregar seus dados a você ou a outro fornecedor em formato portável;
- eliminar os dados tratados com base no seu consentimento e revogar esse consentimento, o que não
  afeta o tratamento feito antes;
- informar com quais terceiros compartilhamos seus dados;
- informar se você pode negar o consentimento e o que acontece se negar: recusar os cookies de
  analytics ou as novidades do produto não muda nada no restante do uso dos nossos sites ou do
  Serviço.

**Você também pode se opor a qualquer momento ao tratamento baseado em legítimo interesse**,
incluindo a pesquisa que fazemos antes de uma demonstração.

Você mesmo pode excluir sua conta do ShellHub Cloud no console, em Account settings. Para todo o
resto, escreva para [contact@shellhub.io](mailto:contact@shellhub.io). Confirmamos o recebimento na
hora e respondemos em até 15 dias. Você também pode reclamar à Autoridade Nacional de Proteção de
Dados ([ANPD](https://www.gov.br/anpd)) ou, na União Europeia, à autoridade de controle do seu país.

## 10. Segurança

Protegemos os dados pessoais com criptografia em trânsito, hashes de senhas e de chaves de API e
acesso restrito à equipe que precisa dele. Se um incidente puser seus dados em risco, avisamos você
e as autoridades como a lei exige.

## 11. Crianças e adolescentes

Nossos sites e o ShellHub Cloud são voltados a profissionais e não se destinam a menores de 18
anos. Não coletamos dados pessoais de crianças ou adolescentes de forma consciente.

## 12. Alterações desta política

Quando alteramos esta política, atualizamos a data no topo. Se a mudança for relevante, avisamos os
titulares de conta do ShellHub Cloud por e-mail ou no console com pelo menos 30 dias de antecedência.

## 13. Idioma

Esta política é publicada em inglês e em português. Para pessoas no Brasil prevalece a versão em
português e, para as demais, a versão em inglês.
