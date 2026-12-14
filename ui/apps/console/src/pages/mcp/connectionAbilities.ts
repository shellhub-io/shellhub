import type { AssignableRole } from "../team/helpers";

const ABILITIES: Record<
  AssignableRole,
  { onFleet: string; withCommands: string }
> = {
  observer: {
    onFleet: "Reads the fleet",
    withCommands: "Reads the fleet and runs commands",
  },
  operator: {
    onFleet: "Reads the fleet and accepts devices",
    withCommands: "Reads the fleet, accepts devices and runs commands",
  },
  administrator: {
    onFleet: "Reads and manages the fleet",
    withCommands: "Reads and manages the fleet, and runs commands",
  },
};

/**
 * The role a connection is minted with: administrator when it manages the fleet, observer
 * otherwise. Running commands does not change it.
 */
export function connectionRole(manage: boolean): AssignableRole {
  return manage ? "administrator" : "observer";
}

/**
 * What a connection can do, in words: what its role allows on the fleet, and whether it runs
 * commands, which the caller decides from its policies and SSH keys. In a legacy namespace no
 * connection runs commands.
 */
export function describeAbilities(
  role: string,
  runsCommands: boolean,
  legacy: boolean | undefined,
): string {
  const abilities = ABILITIES[role as AssignableRole] ?? ABILITIES.observer;

  return legacy || !runsCommands ? abilities.onFleet : abilities.withCommands;
}
