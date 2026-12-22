/** 菜单类型，与服务端一致：1 目录、2 菜单、3 按钮（按钮的权限标识参与鉴权）。 */
export const MENU_TYPE = { button: 3, directory: 1, menu: 2 } as const;

export const MENU_TYPES = [MENU_TYPE.directory, MENU_TYPE.menu, MENU_TYPE.button];
