import type { ReactNode } from "react";
import { TextLink } from "@/components/TextLink";
import type { Locale } from "@/lib/locale";
import { githubUrl, signupUrl } from "@/links";
import type { Milestone } from "./Timeline";

const UPDATEHUB = "https://updatehub.io";
const OSSYSTEMS = "https://ossystems.tech";
const YOCTO = "https://www.yoctoproject.org";
const ZEPHYR = "https://www.zephyrproject.org";
const META_FREESCALE = "https://github.com/Freescale/meta-freescale";
const DEBIAN = "https://www.debian.org";
const HACKER_NEWS = "https://news.ycombinator.com/item?id=22163600";
const OPENEMBEDDED = "https://www.openembedded.org";
const UBOOT = "https://u-boot.org";
const NIXPKGS = "https://github.com/NixOS/nixpkgs";
const BOOK = "https://www.amazon.com/dp/1806695073";

const link = (href: string, text: string) => (
  <TextLink quiet href={href}>
    {text}
  </TextLink>
);

interface Item {
  title: string;
  body: ReactNode;
}

/**
 * AboutCopy is everything the about page says, in one language: the hero, the company and its
 * founder, how ShellHub started, the timeline, the numbers from the field and the words that
 * frame a customer quote. The quotes themselves stay as the customers wrote them.
 */
export interface AboutCopy {
  crumb: string;
  title: string;
  lead: string;
  code: string;
  company: { eyebrow: string; title: string; items: Item[]; more: ReactNode };
  story: { eyebrow: string; title: string; items: Item[] };
  timeline: { eyebrow: string; title: string; milestones: Milestone[] };
  work: {
    eyebrow: string;
    title: string;
    stats: [value: string, label: string, href?: string][];
    at: string;
  };
}

const en: AboutCopy = {
  crumb: "About",
  title: "Built by embedded Linux engineers.",
  lead: "ShellHub is made by O.S. Systems, a company in Pelotas, Brazil, that has built and maintained embedded Linux for products on custom hardware since 2002.",
  code: "See the code",
  company: {
    eyebrow: "The company behind ShellHub",
    title: "O.S. Systems, building embedded Linux since 2002",
    items: [
      {
        title: "Embedded Linux for products",
        body: (
          <>
            We build board support packages, kernels and{" "}
            {link(YOCTO, "Yocto Project")} builds for products on custom
            hardware, and keep them supported for years.
          </>
        ),
      },
      {
        title: "Maintainers upstream",
        body: (
          <>
            Our engineers hold public maintainer roles in the{" "}
            {link(YOCTO, "Yocto Project")}, the {link(ZEPHYR, "Zephyr Project")}
            , mainline {link(UBOOT, "U-Boot")} and {link(NIXPKGS, "nixpkgs")},
            each one checkable in a public repository.
          </>
        ),
      },
      {
        title: "Otavio Salvador, founder and CTO",
        body: (
          <>
            Founded in 2002, the year he became a {link(DEBIAN, "Debian")}{" "}
            Developer, and was release manager of the{" "}
            {link(`${DEBIAN}/devel/debian-installer/`, "Debian Installer")} from
            2008 to 2012. He maintains {link(META_FREESCALE, "meta-freescale")}{" "}
            and co-authored the four editions of{" "}
            {link(BOOK, "Embedded Linux Development Using Yocto Project")}.
          </>
        ),
      },
    ],
    more: (
      <>
        More about the company and its engineering work at{" "}
        {link(OSSYSTEMS, "ossystems.tech")}.
      </>
    ),
  },
  story: {
    eyebrow: "How it started",
    title: "Built for a problem we had",
    items: [
      {
        title: "The problem",
        body: "Our embedded engineers needed to reach devices on customer networks, each one set up differently, to read logs and fix problems in the field.",
      },
      {
        title: "The first users",
        body: "A consulting customer needed the same thing at the time, so the team built ShellHub for both and put it in production.",
      },
      {
        title: "Open source",
        body: (
          <>
            In January 2020 it went out on {link(githubUrl, "GitHub")} and{" "}
            {link(HACKER_NEWS, "Hacker News")}, and passed 100 stars in its
            first days.
          </>
        ),
      },
    ],
  },
  timeline: {
    eyebrow: "Timeline",
    title: "Where ShellHub comes from",
    milestones: [
      [
        "2002",
        <>
          Otavio Salvador founds {link(OSSYSTEMS, "O.S. Systems")} in Pelotas.
          The first work is custom {link(DEBIAN, "Debian")}-based distributions.
        </>,
        "light",
      ],
      [
        "2008",
        <>
          O.S. Systems joins the {link(OPENEMBEDDED, "OpenEmbedded")} community.
        </>,
      ],
      [
        "2010",
        <>
          First contributions to the {link(YOCTO, "Yocto Project")}, in the year
          the project starts.
        </>,
      ],
      [
        "2011",
        <>
          O.S. Systems becomes the maintainer of the Freescale ARM board support
          layer, now {link(META_FREESCALE, "meta-freescale")}, with a commit in
          it every year since.
        </>,
      ],
      [
        "2012",
        <>
          {link(`${OSSYSTEMS}/products/#oel`, "O.S. Systems Embedded Linux")}{" "}
          starts, the company's own Yocto Project platform.
        </>,
      ],
      [
        "2017",
        <>
          O.S. Systems launches {link(UPDATEHUB, "UpdateHub")}, an over-the-air
          update service for embedded Linux devices.
        </>,
      ],
      [
        "2018",
        <>
          {link(UPDATEHUB, "UpdateHub")} support enters the{" "}
          {link(ZEPHYR, "Zephyr Project")} upstream.
        </>,
      ],
      [
        "2020",
        <>
          {link(githubUrl, "ShellHub")} is released as open source. Announced on{" "}
          {link(HACKER_NEWS, "Hacker News")}, it passes 100 stars on GitHub in
          its first days.
        </>,
        "strong",
      ],
      [
        "2021",
        "The first ShellHub Enterprise instance managed by O.S. Systems starts running for a customer.",
        "light",
      ],
      [
        "2022",
        <>{link(signupUrl, "ShellHub Cloud")} opens as a hosted service.</>,
        "light",
      ],
      ["2023", "ShellHub passes 1,000 stars on GitHub."],
      [
        "Today",
        <>
          We are building ShellHub for{" "}
          {link("/use-cases#ai-agents", "AI agents")} as well as people, for the
          agentic era of operations.
        </>,
        "light",
      ],
    ],
  },
  work: {
    eyebrow: "Trusted in the field",
    title: "ShellHub at work",
    stats: [
      ["150,000+", "devices reached through ShellHub"],
      ["2M+", "downloads of the ShellHub agent"],
      ["50,000+", "downloads of the ShellHub server"],
      ["6,000+", "ShellHub Cloud users"],
      ["50+", "countries using ShellHub"],
      ["2,000+", "stars on GitHub", githubUrl],
    ],
    at: "at",
  },
};

const ptBR: AboutCopy = {
  crumb: "Sobre",
  title: "Feito por engenheiros de Linux embarcado.",
  lead: "O ShellHub é feito pela O.S. Systems, uma empresa de Pelotas, no Brasil, que constrói e mantém Linux embarcado para produtos em hardware próprio desde 2002.",
  code: "Ver o código",
  company: {
    eyebrow: "A empresa por trás do ShellHub",
    title: "O.S. Systems, construindo Linux embarcado desde 2002",
    items: [
      {
        title: "Linux embarcado para produtos",
        body: (
          <>
            Construímos BSPs, kernels e builds do {link(YOCTO, "Yocto Project")}{" "}
            para produtos em hardware próprio, e mantemos o suporte deles por
            anos.
          </>
        ),
      },
      {
        title: "Mantenedores upstream",
        body: (
          <>
            Os nossos engenheiros têm papéis públicos de mantenedor no{" "}
            {link(YOCTO, "Yocto Project")}, no {link(ZEPHYR, "Zephyr Project")},
            no {link(UBOOT, "U-Boot")} mainline e no {link(NIXPKGS, "nixpkgs")},
            cada um verificável num repositório público.
          </>
        ),
      },
      {
        title: "Otavio Salvador, fundador e CTO",
        body: (
          <>
            Fundou a empresa em 2002, o ano em que se tornou Desenvolvedor{" "}
            {link(DEBIAN, "Debian")}, e foi release manager do{" "}
            {link(`${DEBIAN}/devel/debian-installer/`, "Debian Installer")} de
            2008 a 2012. Mantém o {link(META_FREESCALE, "meta-freescale")} e é
            coautor das quatro edições de{" "}
            {link(BOOK, "Embedded Linux Development Using Yocto Project")}.
          </>
        ),
      },
    ],
    more: (
      <>
        Mais sobre a empresa e o trabalho de engenharia dela em{" "}
        {link(OSSYSTEMS, "ossystems.tech")}.
      </>
    ),
  },
  story: {
    eyebrow: "Como começou",
    title: "Feito para um problema que a gente tinha",
    items: [
      {
        title: "O problema",
        body: "Os nossos engenheiros de embarcados precisavam alcançar dispositivos em redes de clientes, cada uma configurada de um jeito, para ler logs e resolver problemas em campo.",
      },
      {
        title: "Os primeiros usuários",
        body: "Um cliente de consultoria precisava da mesma coisa na época, então o time construiu o ShellHub para os dois e colocou em produção.",
      },
      {
        title: "Open source",
        body: (
          <>
            Em janeiro de 2020 ele saiu no {link(githubUrl, "GitHub")} e no{" "}
            {link(HACKER_NEWS, "Hacker News")}, e passou de 100 estrelas nos
            primeiros dias.
          </>
        ),
      },
    ],
  },
  timeline: {
    eyebrow: "Linha do tempo",
    title: "De onde o ShellHub vem",
    milestones: [
      [
        "2002",
        <>
          Otavio Salvador funda a {link(OSSYSTEMS, "O.S. Systems")} em Pelotas.
          O primeiro trabalho são distribuições sob medida baseadas em{" "}
          {link(DEBIAN, "Debian")}.
        </>,
        "light",
      ],
      [
        "2008",
        <>
          A O.S. Systems entra na comunidade{" "}
          {link(OPENEMBEDDED, "OpenEmbedded")}.
        </>,
      ],
      [
        "2010",
        <>
          Primeiras contribuições ao {link(YOCTO, "Yocto Project")}, no ano em
          que o projeto começa.
        </>,
      ],
      [
        "2011",
        <>
          A O.S. Systems passa a manter a layer de suporte às placas ARM da
          Freescale, hoje {link(META_FREESCALE, "meta-freescale")}, com um
          commit nela todo ano desde então.
        </>,
      ],
      [
        "2012",
        <>
          Começa o{" "}
          {link(`${OSSYSTEMS}/products/#oel`, "O.S. Systems Embedded Linux")}, a
          plataforma Yocto Project da própria empresa.
        </>,
      ],
      [
        "2017",
        <>
          A O.S. Systems lança o {link(UPDATEHUB, "UpdateHub")}, um serviço de
          atualização over-the-air para dispositivos Linux embarcados.
        </>,
      ],
      [
        "2018",
        <>
          O suporte ao {link(UPDATEHUB, "UpdateHub")} entra no upstream do{" "}
          {link(ZEPHYR, "Zephyr Project")}.
        </>,
      ],
      [
        "2020",
        <>
          O {link(githubUrl, "ShellHub")} é lançado como open source. Anunciado
          no {link(HACKER_NEWS, "Hacker News")}, passa de 100 estrelas no GitHub
          nos primeiros dias.
        </>,
        "strong",
      ],
      [
        "2021",
        "A primeira instância do ShellHub Enterprise gerenciada pela O.S. Systems começa a rodar para um cliente.",
        "light",
      ],
      [
        "2022",
        <>O {link(signupUrl, "ShellHub Cloud")} abre como serviço hospedado.</>,
        "light",
      ],
      ["2023", "O ShellHub passa de 1.000 estrelas no GitHub."],
      [
        "Hoje",
        <>
          Estamos construindo o ShellHub para{" "}
          {link("/use-cases#ai-agents", "agentes de IA")} tanto quanto para
          pessoas, para a era agêntica das operações.
        </>,
        "light",
      ],
    ],
  },
  work: {
    eyebrow: "Confiado em campo",
    title: "O ShellHub em ação",
    stats: [
      ["150.000+", "dispositivos alcançados pelo ShellHub"],
      ["2M+", "downloads do agent do ShellHub"],
      ["50.000+", "downloads do servidor do ShellHub"],
      ["6.000+", "usuários do ShellHub Cloud"],
      ["50+", "países usando o ShellHub"],
      ["2.000+", "estrelas no GitHub", githubUrl],
    ],
    at: "na",
  },
};

/**
 * aboutCopy returns the about page's copy in locale: Brazilian Portuguese for pt-BR, English for
 * every other locale.
 */
export const aboutCopy = (locale: Locale): AboutCopy =>
  locale === "pt-BR" ? ptBR : en;
