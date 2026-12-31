const CAN: Record<string, { name: string; can: string }> = {
  owner: {
    name: "Owner",
    can: "Does everything, even billing and deleting the namespace",
  },
  administrator: {
    name: "Administrator",
    can: "Manages devices, people, keys and access policies",
  },
  operator: {
    name: "Operator",
    can: "Approves new devices, and connects where allowed",
  },
  observer: {
    name: "Observer",
    can: "Sees devices and sessions, but cannot connect",
  },
};

/**
 * A role by name and what it lets someone do, in a few words. A role this build does not know keeps
 * the server's name and says nothing more.
 */
export function roleWords(role: string): { name: string; can?: string } {
  return CAN[role] ?? { name: role };
}
