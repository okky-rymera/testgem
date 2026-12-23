import { useInfiniteQuery, useIsMutating, useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { useMatch } from 'react-router'

import { setTimeZone, type CaseListContext } from '@/lib/helpers'

import { api, ApiError, apiKept } from './client'
import type {
  AISettings,
  AISettingsUpdate,
  AIStatus,
  Activity,
  Attachment,
  AuditPage,
  Automation,
  AutomationRating,
  BugDraft,
  Case,
  CaseBulk,
  CaseBulkResult,
  CaseCode,
  CodeCheckList,
  CodeIssue,
  CaseCodeMap,
  CaseCreate,
  CaseIssue,
  CaseList,
  SearchResult,
  CaseMove,
  CaseNeighbors,
  CaseRunResult,
  CasePreviewInput,
  CaseSave,
  DefinitionDetail,
  DefinitionEntry,
  DefinitionInput,
  CodeMap,
  DataSet,
  DataSetInput,
  DraftRequest,
  EmbedSettings,
  EmbedSettingsUpdate,
  Folder,
  FolderChange,
  FolderHistoryItem,
  FolderInput,
  FolderTextChange,
  FolderUpdate,
  GitHubSettings,
  GitHubSettingsUpdate,
  RepoAccess,
  Group,
  GroupInput,
  Inbox,
  InboxReject,
  InboxRejected,
  InstallSettings,
  InstallUpdate,
  KeyCheck,
  MemberToken,
  Overview,
  PickState,
  Precondition,
  ProfileSaved,
  ProfileUpdate,
  Project,
  ProjectAccess,
  ProjectAccessUpdate,
  ProjectCreate,
  ProjectUpdate,
  Queued,
  ResultUpdate,
  Role,
  RowHistory,
  RowSuggestions,
  RunChange,
  RunCreate,
  RunItem,
  RunList,
  RunSummary,
  RunType,
  RunTypeInput,
  Session,
  SharedChange,
  SharedContent,
  SharedCreate,
  SharedSave,
  SharedPickList,
  SharedStep,
  SharedSummary,
  SharedUsage,
  SharedVersion,
  SignedOut,
  StepImage,
  StepSuggestions,
  SuggestionEdit,
  SyncReport,
  TestResult,
  Token,
  TrendPoint,
  User,
  UserCreate,
  UserUpdate,
  Version,
} from './types'

// ---- Session ---------------------------------------------------------------

export const useSession = () =>
  useQuery({ queryKey: ['session'], queryFn: () => api<Session>('GET', '/session'), staleTime: 60_000 })

/** The signed-in user. Use it only below the sign-in guard. */
/**
 * The signed-in member. On a page of a project (/p/KEY/…) the role is the role
 * of the member in that project: a project can give a member another role than
 * the install does. While the project loads, the role is "viewer", so that no
 * control shows that the member cannot use.
 */
export function useMe(): User {
  const me = useSession().data!.user!
  const key = useMatch('/p/:key/*')?.params.key
  const project = useProject(key ?? '', key !== undefined)
  if (key === undefined) return me
  return { ...me, role: project.data?.my_role ?? 'viewer' }
}

/**
 * Applies the choices of the member to the page: the appearance (the class
 * "dark" on the page) and the time zone of the dates. With "system", the page
 * follows the device, also when the device changes while the page is open.
 */
export function usePrefs() {
  const prefs = useSession().data?.prefs
  const theme = prefs?.theme ?? 'system'
  const zone = prefs?.time_zone ?? ''
  // The dates read the time zone while they render, so set it before the screens render.
  setTimeZone(zone)
  useEffect(() => {
    const device = window.matchMedia('(prefers-color-scheme: dark)')
    const apply = () => document.documentElement.classList.toggle('dark', theme === 'dark' || (theme === 'system' && device.matches))
    apply()
    device.addEventListener('change', apply)
    return () => device.removeEventListener('change', apply)
  }, [theme])
}

/** The shortest password that the install allows. An admin sets it in Admin › Security. */
export function usePasswordMin(): number {
  return useSession().data?.min_password ?? 10
}

/** The role of the signed-in member for the install: for members, groups, new projects and the admin pages. */
export function useInstallRole(): Role {
  return useSession().data!.user!.role
}

export function canWrite(u: User) {
  return u.role !== 'viewer'
}
export function canManage(u: User) {
  return u.role === 'admin' || u.role === 'lead'
}

// ---- Members ---------------------------------------------------------------

export const useUsers = () => useQuery({ queryKey: ['users'], queryFn: () => api<User[]>('GET', '/users') })

export function useCreateUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: UserCreate) => api<User>('POST', '/users', in_),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] }),
  })
}

export function useUpdateUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...in_ }: Partial<UserUpdate> & { id: number }) => api<User>('PATCH', `/users/${id}`, in_),
    onSuccess: () => {
      // A new password removes the API tokens of that member.
      qc.invalidateQueries({ queryKey: ['all-tokens'] })
      qc.invalidateQueries({ queryKey: ['tokens'] })
      // The change counts as done when the list shows it, so a select never jumps back to the old value.
      return qc.invalidateQueries({ queryKey: ['users'] })
    },
  })
}

// ---- Groups and projects ---------------------------------------------------

export const useGroups = () => useQuery({ queryKey: ['groups'], queryFn: () => api<Group[]>('GET', '/groups') })

export function useCreateGroup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: GroupInput) => api<Group>('POST', '/groups', in_),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['groups'] }),
  })
}

export const useProjects = () =>
  useQuery({ queryKey: ['projects'], queryFn: () => api<Project[]>('GET', '/projects') })

export const useProject = (key: string, enabled = true) =>
  useQuery({ queryKey: ['project', key], queryFn: () => api<Project>('GET', `/projects/${key}`), enabled })

/** Who can open the project, and the role of each member in it. */
export const useProjectAccess = (key: string) =>
  useQuery({ queryKey: ['project', key, 'access'], queryFn: () => api<ProjectAccess>('GET', `/projects/${key}/access`) })

export function useSaveProjectAccess(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: ProjectAccessUpdate) => api<ProjectAccess>('PUT', `/projects/${key}/access`, in_),
    // A change of the access can change what each page shows.
    onSuccess: () => qc.invalidateQueries(),
  })
}

export const useKeyCheck = (key: string, name: string, project?: string) =>
  useQuery({
    queryKey: ['key-check', key, name, project],
    queryFn: () =>
      api<KeyCheck>(
        'GET',
        `/key-check?${new URLSearchParams({ key, name, ...(project ? { project } : {}) })}`,
      ),
    enabled: key !== '' || name !== '',
    placeholderData: (prev) => prev,
  })

export function useCreateProject() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: ProjectCreate) => api<Project>('POST', '/projects', in_),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['projects'] }),
  })
}

/** Makes the sample project, or gives the one that is there. For a lead or an admin of the install. */
export function useSampleProject() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<Project>('POST', '/sample-project'),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['projects'] }),
  })
}

/** Gives a project a star for the signed-in member, or takes it away. */
export function useStarProject() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ key, on }: { key: string; on: boolean }) => api<void>(on ? 'PUT' : 'DELETE', `/projects/${key}/star`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['projects'] }),
  })
}

/** Moves a project to a group, or to no group, from the list of projects. */
export function useMoveProject() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ key, group }: { key: string; group: number | null }) =>
      api<Project>('PATCH', `/projects/${key}`, group === null ? { no_group: true } : { group_id: group }),
    onSuccess: () => qc.invalidateQueries(),
  })
}

export function useUpdateProject(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: Partial<ProjectUpdate>) => api<Project>('PATCH', `/projects/${key}`, in_),
    onSuccess: () => qc.invalidateQueries(),
  })
}

export function useDeleteProject(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (confirm: string) =>
      api<void>('DELETE', `/projects/${key}?${new URLSearchParams({ confirm })}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['projects'] }),
  })
}

// ---- Folders ---------------------------------------------------------------

export const useFolders = (key: string, kind: 'case' | 'shared') =>
  useQuery({
    queryKey: ['folders', key, kind],
    queryFn: () => api<Folder[]>('GET', `/projects/${key}/folders?kind=${kind}`),
  })

export function useFolderActions(key: string) {
  const qc = useQueryClient()
  // The other lists that show folders. The list of folders itself loads again in each onSuccess, one time.
  const done = () => {
    qc.invalidateQueries({ queryKey: ['cases', key] })
    qc.invalidateQueries({ queryKey: ['shared', key] })
    // A case shows the preconditions of its folders, and their changes in its history.
    qc.invalidateQueries({ queryKey: ['case', key] })
    qc.invalidateQueries({ queryKey: ['case-versions', key] })
  }
  return {
    create: useMutation({
      mutationFn: (in_: FolderInput) => api<Folder>('POST', `/projects/${key}/folders`, in_),
      // The create ends when the folders are read again, so the dialog closes with the new folder in the list.
      onSuccess: () => {
        done()
        return qc.invalidateQueries({ queryKey: ['folders', key] })
      },
    }),
    update: useMutation({
      // A field that is not sent keeps the stored value, so a save of one field does not undo
      // a change of the other that another member saved.
      mutationFn: ({
        id,
        name,
        description,
        preconditions,
        rev,
        tags,
      }: {
        id: number
        name?: string
        description?: string
        preconditions?: Precondition[]
        rev?: number
        tags?: string[]
      }) =>
        api<void>('PATCH', `/projects/${key}/folders/${id}`, {
          name: name ?? null,
          description: description ?? null,
          description_rev: null, // for a program: a member in the browser sees the full text
          preconditions: preconditions ?? null,
          preconditions_rev: rev ?? null,
          tags: tags ?? null,
          parent_id: null,
          no_parent: null,
        } satisfies FolderUpdate),
      // The promise of the save ends when the folders are read again, so "Saved" shows the new text.
      onSuccess: (_, vars) => {
        done()
        if (vars.tags) {
          // Each case in the folder counts as having its tags: the suggestions, the search and the run types change.
          qc.invalidateQueries({ queryKey: ['tags', key] })
          qc.invalidateQueries({ queryKey: ['run-types', key] })
        }
        return qc.invalidateQueries({ queryKey: ['folders', key] })
      },
    }),
    move: useMutation({
      // parent null moves the folder to the top level. The folders and the cases inside it go with it.
      mutationFn: ({ id, parent }: { id: number; parent: number | null }) =>
        api<void>('PATCH', `/projects/${key}/folders/${id}`, {
          name: null,
          description: null,
          description_rev: null,
          preconditions: null,
          preconditions_rev: null,
          tags: null,
          parent_id: parent,
          no_parent: parent === null,
        } satisfies FolderUpdate),
      // The cases inside get the preconditions and the tags of their new folders above: the run types count by them.
      // The move ends when the folders are read again, so the tree shows the new place when the dialog closes.
      // A folder and its cases mention the definitions of their folders above, and the case list of a run groups by folder.
      onSuccess: () => {
        done()
        qc.invalidateQueries({ queryKey: ['run-types', key] })
        qc.invalidateQueries({ queryKey: ['definitions', key] })
        qc.invalidateQueries({ queryKey: ['run', key] })
        return qc.invalidateQueries({ queryKey: ['folders', key] })
      },
    }),
    remove: useMutation({
      mutationFn: (id: number) => api<void>('DELETE', `/projects/${key}/folders/${id}`),
      // The delete ends when the folders are read again, so the spinner stays until the folder is gone.
      onSuccess: () => {
        done()
        return qc.invalidateQueries({ queryKey: ['folders', key] })
      },
    }),
  }
}

// The key is below "folders", so each save of a folder loads its open history again.
/** The changes of the name, the description and the preconditions of a folder, the newest first. */
export const useFolderHistory = (key: string, id: number) =>
  useQuery({
    queryKey: ['folders', key, 'history', id],
    queryFn: () => api<FolderHistoryItem[]>('GET', `/projects/${key}/folders/${id}/changes`),
  })

/** The lines of one change of a name or a description. A change never changes. */
export const useFolderChange = (key: string, folder: number, change: number) =>
  useQuery({
    queryKey: ['folder-change', key, folder, change],
    queryFn: () => api<FolderTextChange>('GET', `/projects/${key}/folders/${folder}/changes/${change}`),
    staleTime: Infinity,
  })

/** Puts back the name or the description from before a change. */
export function useRestoreFolderText(key: string, folder: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (change: number) => api<void>('POST', `/projects/${key}/folders/${folder}/changes/${change}/restore`),
    // The cases and the shared steps show the names of their folders. The restore ends when the folders are read again.
    onSuccess: () => {
      for (const k of ['cases', 'case', 'case-versions', 'shared']) qc.invalidateQueries({ queryKey: [k, key] })
      return qc.invalidateQueries({ queryKey: ['folders', key] })
    },
  })
}

/**
 * Saves the preconditions of a folder. Each save sends the whole list with the
 * count of changes (preconditions_rev) that the screen read, so it does not undo
 * the change of another member. The saves of one screen go one after the other,
 * and each one starts from the list that the save before it left.
 */
export function useSaveFolderPreconditions(key: string, folderId: number) {
  const qc = useQueryClient()
  const { update } = useFolderActions(key)
  const chain = useRef<Promise<unknown>>(Promise.resolve())
  return (build: (list: Precondition[]) => Precondition[]) => {
    const run = chain.current
      .catch(() => undefined)
      .then(() => {
        const f = qc.getQueryData<Folder[]>(['folders', key, 'case'])?.find((x) => x.id === folderId)
        if (!f) throw new ApiError(404, 'This folder is gone. Reload the page.')
        // The promise ends when the folders are read again, with the new count.
        return update.mutateAsync({ id: folderId, preconditions: build(f.preconditions), rev: f.preconditions_rev })
      })
    chain.current = run
    return run
  }
}

/**
 * Saves the tags of a folder. Each save sends the whole list. The saves of one
 * screen go one after the other, and each one starts from the list that the
 * save before it left, so two quick clicks do not undo each other.
 */
export function useSaveFolderTags(key: string, folderId: number) {
  const qc = useQueryClient()
  const { update } = useFolderActions(key)
  const chain = useRef<Promise<unknown>>(Promise.resolve())
  return (build: (tags: string[]) => string[]) => {
    const run = chain.current
      .catch(() => undefined)
      .then(() => {
        const f = qc.getQueryData<Folder[]>(['folders', key, 'case'])?.find((x) => x.id === folderId)
        if (!f) throw new ApiError(404, 'This folder is gone. Reload the page.')
        return update.mutateAsync({ id: folderId, tags: build(f.tags) })
      })
    chain.current = run
    return run
  }
}

// ---- Test cases ------------------------------------------------------------

export const useCases = (key: string, params: Record<string, string>, enabled = true) =>
  useQuery({
    queryKey: ['cases', key, params],
    queryFn: () => api<CaseList>('GET', `/projects/${key}/cases?${new URLSearchParams(params)}`),
    enabled,
    // A new filter keeps the old rows on the screen until the new ones come; never the rows of another project.
    placeholderData: (prev, q) => (q?.queryKey[1] === key ? prev : undefined),
  })

/**
 * "Preview run" of the case editor: the draft as a run would show it, with one result for each data row. It saves
 * nothing. The key holds the draft, so a change of the draft reads the preview again.
 */
export const useCasePreview = (key: string, input: CasePreviewInput, enabled: boolean) =>
  useQuery({
    queryKey: ['case-preview', key, input],
    queryFn: () => api<RunItem>('POST', `/projects/${key}/cases/preview`, input),
    enabled,
    gcTime: 0,
  })

/**
 * The search of a project: folders and cases in one list. The key starts with "cases", so each change of a case
 * (which reads the case lists again) reads the search again too.
 */
export const useSearch = (key: string, params: Record<string, string>, enabled = true) =>
  useQuery({
    queryKey: ['cases', key, 'search', params],
    queryFn: () => api<SearchResult>('GET', `/projects/${key}/search?${new URLSearchParams(params)}`),
    enabled,
    placeholderData: (prev, q) => (q?.queryKey[1] === key ? prev : undefined),
  })

export const useTags = (key: string) =>
  useQuery({ queryKey: ['tags', key], queryFn: () => api<string[]>('GET', `/projects/${key}/tags`) })

export const useCase = (key: string, number: number | null) =>
  useQuery({
    queryKey: ['case', key, number],
    queryFn: () => api<Case>('GET', `/projects/${key}/cases/${number}`),
    enabled: number !== null,
  })

export const useCaseVersions = (key: string, number: number, enabled: boolean) =>
  useQuery({
    queryKey: ['case-versions', key, number],
    queryFn: () => api<Version[]>('GET', `/projects/${key}/cases/${number}/versions`),
    enabled,
  })

/** The new versions of shared steps that changed a case. They are not versions of the case. */
export const useCaseSharedChanges = (key: string, number: number) =>
  useQuery({
    queryKey: ['case-versions', key, number, 'shared'],
    queryFn: () => api<SharedChange[]>('GET', `/projects/${key}/cases/${number}/shared-changes`),
  })

/** The changes of the preconditions of the folders of a case. They are not versions of the case. */
export const useCaseFolderChanges = (key: string, number: number) =>
  useQuery({
    queryKey: ['case-versions', key, number, 'folders'],
    queryFn: () => api<FolderChange[]>('GET', `/projects/${key}/cases/${number}/folder-changes`),
  })

/** The steps that the AI wrote for a case after a request. It asks again every few seconds while the AI works. */
export const useStepSuggestions = (key: string, number: number | null) =>
  useQuery({
    queryKey: ['step-suggestions', key, number],
    queryFn: () => api<StepSuggestions>('GET', `/projects/${key}/cases/${number}/step-suggestions`),
    enabled: number !== null,
    refetchInterval: (q) => (q.state.data?.waiting ? 3000 : false),
  })

export function useStepSuggestionActions(key: string, number: number) {
  const qc = useQueryClient()
  const base = `/projects/${key}/cases/${number}/step-suggestions`
  return {
    ask: useMutation({
      mutationFn: (text: string) => api<Queued>('POST', base, { text }),
      onSuccess: () => qc.invalidateQueries({ queryKey: ['step-suggestions', key, number] }),
    }),
    decide: useMutation({
      mutationFn: ({ id, status }: { id: number; status: 'added' | 'dismissed' }) => api<StepSuggestions>('POST', `${base}/${id}`, { status }),
      onSuccess: (data) => qc.setQueryData(['step-suggestions', key, number], data),
    }),
  }
}

/** The data rows that the AI suggests for a case. It asks again every few seconds while the AI works. */
export const useRowSuggestions = (key: string, number: number | null) =>
  useQuery({
    queryKey: ['row-suggestions', key, number],
    queryFn: () => api<RowSuggestions>('GET', `/projects/${key}/cases/${number}/row-suggestions`),
    enabled: number !== null,
    refetchInterval: (q) => (q.state.data?.waiting ? 3000 : false),
  })

export function useRowSuggestionActions(key: string, number: number) {
  const qc = useQueryClient()
  const base = `/projects/${key}/cases/${number}/row-suggestions`
  return {
    ask: useMutation({
      mutationFn: () => api<Queued>('POST', base),
      onSuccess: () => qc.invalidateQueries({ queryKey: ['row-suggestions', key, number] }),
    }),
    decide: useMutation({
      mutationFn: ({ id, status }: { id: number; status: 'added' | 'dismissed' }) => api<RowSuggestions>('POST', `${base}/${id}`, { status }),
      onSuccess: (data) => qc.setQueryData(['row-suggestions', key, number], data),
    }),
  }
}

export const useDataSets = (key: string, enabled = true) =>
  useQuery({ queryKey: ['data-sets', key], queryFn: () => api<DataSet[]>('GET', `/projects/${key}/data-sets`), enabled })

/** Create, change and delete a data set. A change shows in each case that uses the set. */
export function useDataSetActions(key: string) {
  const qc = useQueryClient()
  const done = () => {
    for (const k of ['cases', 'case']) qc.invalidateQueries({ queryKey: [k, key] })
    return qc.invalidateQueries({ queryKey: ['data-sets', key] })
  }
  return {
    // Create and save do not wait for the list: the edit dialog of a data set reloads its form while the list loads.
    create: useMutation({
      mutationFn: (in_: DataSetInput) => api<DataSet>('POST', `/projects/${key}/data-sets`, in_),
      onSuccess: () => void done(),
    }),
    save: useMutation({
      mutationFn: ({ id, ...in_ }: DataSetInput & { id: number }) => api<DataSet>('PUT', `/projects/${key}/data-sets/${id}`, in_),
      onSuccess: () => void done(),
    }),
    // A delete stays busy until the list shows the change, so the deleted set does not stay after its spinner.
    remove: useMutation({ mutationFn: (id: number) => api<void>('DELETE', `/projects/${key}/data-sets/${id}`), onSuccess: done }),
  }
}

/** The place of a case in the case list that it was opened from (its folder and sort). */
export const useCaseNeighbors = (key: string, number: number | null, list: CaseListContext) =>
  useQuery({
    queryKey: ['case-neighbors', key, number, list],
    queryFn: () => {
      const params: Record<string, string> = { sort: list.sort }
      if (list.desc) params.dir = 'desc'
      if (list.folder) params.folder = list.folder
      return api<CaseNeighbors>('GET', `/projects/${key}/cases/${number}/neighbors?${new URLSearchParams(params)}`)
    },
    enabled: number !== null,
  })

/** The query of one test of a case: "" for the test that most needs a person. */
const testQuery = (test?: number | null) => (test ? `?test=${test}` : '')

/**
 * The tests of an automated case, with the details of one test: the test with the ID `test`, or with no ID the
 * test that most needs a person.
 */
export function useCaseCode(key: string, number: number, enabled = true, test?: number | null) {
  const qc = useQueryClient()
  const code = useQuery({
    enabled,
    queryKey: ['case-code', key, number, test ?? 0],
    queryFn: () => api<CaseCode>('GET', `/projects/${key}/cases/${number}/code${testQuery(test)}`),
    // A click on another test of the same case keeps the tab on the screen while that test loads.
    placeholderData: (prev, q) => (q?.queryKey[1] === key && q?.queryKey[2] === number ? prev : undefined),
    // While the AI checks the test, ask again until its answer is there.
    refetchInterval: (q) => (q.state.data?.compare === 'waiting' && q.state.data.wait === 'ai' ? 3000 : false),
  })
  // The result of a check changes the status of the case too: load the case again when the wait ends.
  const compare = code.data?.compare
  const waited = useRef(false)
  useEffect(() => {
    if (compare === undefined) return
    if (waited.current && compare !== 'waiting') qc.invalidateQueries({ queryKey: ['case', key] })
    waited.current = compare === 'waiting'
  }, [compare, key, qc])
  return code
}

/** The code map of a project: its totals, the case gap, the cases with no code and the work of the map tool. */
export const useCodeMap = (key: string) => useQuery({ queryKey: ['code-map', key], queryFn: () => api<CodeMap>('GET', `/projects/${key}/code-map`) })

/** The parts of the code that the code map gives one case. */
export const useCaseCodeMap = (key: string, number: number) =>
  useQuery({ queryKey: ['case-code-map', key, number], queryFn: () => api<CaseCodeMap>('GET', `/projects/${key}/cases/${number}/code-map`) })

/** Asks the AI to change the case so that it says what its test code does. The proposal comes to the AI inbox. */
export function useCodeUpdate(key: string, number: number, test?: number | null) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<Queued>('POST', `/projects/${key}/cases/${number}/code-update${testQuery(test)}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['ai-status'] })
      qc.invalidateQueries({ queryKey: ['inbox', key] })
    },
  })
}

/**
 * What a person does with a test that does not follow its case: "This is fine", the draft of an issue, and the
 * issue on GitHub. Each changes the state of the case, the AI inbox and the list of checks.
 */
export function useCodeReview(key: string, number: number, test?: number | null) {
  const qc = useQueryClient()
  const done = (code: CaseCode) => {
    qc.setQueryData(['case-code', key, number, test ?? 0], code)
    // The other tests of the case show the new state of the case too.
    qc.invalidateQueries({ queryKey: ['case-code', key, number], predicate: (q) => q.queryKey[3] !== (test ?? 0) })
    for (const k of ['case', 'cases', 'inbox', 'code-checks', 'overview', 'case-versions']) qc.invalidateQueries({ queryKey: [k, key] })
  }
  return {
    /** "This is fine". review_rev names the code and the case that the person saw. */
    accept: useMutation({
      mutationFn: (reviewRev: string) => api<CaseCode>('POST', `/projects/${key}/cases/${number}/code-ok${testQuery(test)}`, { review_rev: reviewRev }),
      onSuccess: done,
      // A refusal means that the test or the case changed: show what it is now.
      onError: () => qc.invalidateQueries({ queryKey: ['case-code', key, number] }),
    }),
    draftIssue: useMutation({ mutationFn: () => api<CodeIssue>('POST', `/projects/${key}/cases/${number}/code-issue-draft${testQuery(test)}`) }),
    fileIssue: useMutation({
      mutationFn: (in_: CodeIssue) => api<CaseCode>('POST', `/projects/${key}/cases/${number}/code-issue${testQuery(test)}`, in_),
      onSuccess: done,
    }),
  }
}

/** The checks of the changed tests of a project, the newest first. result: "" for all, or one result. */
export const useCodeChecks = (key: string, result: string, limit: number) =>
  useQuery({
    queryKey: ['code-checks', key, result, limit],
    queryFn: () => api<CodeCheckList>('GET', `/projects/${key}/code-checks?result=${result}&limit=${limit}`),
    refetchInterval: 15_000,
    // A new filter or a longer list keeps the old rows on the screen until the new ones come.
    placeholderData: (prev, q) => (q?.queryKey[1] === key ? prev : undefined),
  })

/** "Not OK": a lead or an admin takes back an OK of a changed test. */
export function useCheckNotOK(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>('POST', `/projects/${key}/code-checks/${id}/not-ok`),
    onSettled: () => qc.invalidateQueries(),
  })
}

export const useCaseResults = (key: string, number: number | null) =>
  useQuery({
    queryKey: ['case-results', key, number],
    queryFn: () => api<CaseRunResult[]>('GET', `/projects/${key}/cases/${number}/results`),
    enabled: number !== null,
  })

/** Refreshes all that can show a case of the project. */
function useCaseChanged(key: string) {
  const qc = useQueryClient()
  return (c: Case) => {
    qc.setQueryData(['case', key, c.number], c)
    // case-code: the steps of the case are compared with the code of its test.
    // code-map, case-code-map: a new version of a case marks its links of the code map.
    for (const k of ['cases', 'case-versions', 'case-neighbors', 'case-code', 'code-map', 'case-code-map', 'data-sets', 'folders', 'tags', 'shared', 'shared-usage', 'project', 'overview', 'definitions', 'definition'])
      qc.invalidateQueries({ queryKey: [k, key] })
    qc.invalidateQueries({ queryKey: ['projects'] })
  }
}

export function useCreateCase(key: string) {
  const changed = useCaseChanged(key)
  return useMutation({
    mutationFn: (in_: CaseCreate) => api<Case>('POST', `/projects/${key}/cases`, in_),
    onSuccess: changed,
  })
}

export function useSaveCase(key: string, number: number) {
  const changed = useCaseChanged(key)
  return useMutation({
    mutationFn: (in_: CaseSave) => api<Case>('PUT', `/projects/${key}/cases/${number}`, in_),
    onSuccess: changed,
  })
}

export function useMoveCase(key: string, number: number) {
  const changed = useCaseChanged(key)
  return useMutation({
    mutationFn: (in_: Partial<CaseMove>) => api<Case>('PATCH', `/projects/${key}/cases/${number}`, in_),
    onSuccess: changed,
  })
}

/** One change to many cases of the case list. */
export function useBulkCases(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: Partial<CaseBulk>) => api<CaseBulkResult>('POST', `/projects/${key}/cases/bulk`, in_),
    // The change ends when the case list is read again, so the bar stays busy until the rows show the change.
    onSuccess: () => {
      for (const k of ['case', 'case-versions', 'case-neighbors', 'case-counts', 'folders', 'tags', 'project'])
        qc.invalidateQueries({ queryKey: [k, key] })
      qc.invalidateQueries({ queryKey: ['projects'] })
      return qc.invalidateQueries({ queryKey: ['cases', key] })
    },
  })
}

export function useRestoreCase(key: string, number: number) {
  const changed = useCaseChanged(key)
  return useMutation({
    mutationFn: (version: number) =>
      api<Case>('POST', `/projects/${key}/cases/${number}/restore`, { version }),
    onSuccess: changed,
  })
}

// ---- Shared steps ----------------------------------------------------------

export const useSharedList = (key: string) =>
  useQuery({
    queryKey: ['shared', key],
    queryFn: () => api<SharedSummary[]>('GET', `/projects/${key}/shared-steps`),
  })

/**
 * The search of the picker "Insert shared steps": 25 shared steps at a time, with their lines.
 * folder: '' for all folders, 'none', or a folder ID. The old results stay on the screen while a new search loads.
 */
export const useSharedSearch = (key: string, q: string, folder: string) =>
  useInfiniteQuery({
    queryKey: ['shared', key, 'search', q, folder],
    initialPageParam: 0,
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ q, offset: String(pageParam) })
      if (folder) p.set('folder', folder)
      return api<SharedPickList>('GET', `/projects/${key}/shared-steps/search?${p}`)
    },
    getNextPageParam: (last, all) => {
      const n = all.reduce((sum, page) => sum + page.shared.length, 0)
      return n < last.total ? n : undefined
    },
    placeholderData: (prev) => prev,
  })

export const useShared = (key: string, number: number | null) =>
  useQuery({
    queryKey: ['shared', key, number],
    queryFn: () => api<SharedStep>('GET', `/projects/${key}/shared-steps/${number}`),
    enabled: number !== null,
  })

export const useSharedUsage = (key: string, number: number | null) =>
  useQuery({
    queryKey: ['shared-usage', key, number],
    queryFn: () => api<SharedUsage[]>('GET', `/projects/${key}/shared-steps/${number}/usage`),
    enabled: number !== null,
  })

export function useSaveShared(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ number, ...in_ }: (SharedCreate | SharedSave) & { number: number | null }) =>
      number === null
        ? api<SharedStep>('POST', `/projects/${key}/shared-steps`, in_)
        : api<SharedStep>('PUT', `/projects/${key}/shared-steps/${number}`, in_),
    onSuccess: (x) => {
      // The page takes the saved version at once, as the case editor does. Until the reload came, the old
      // version in the cache looked like a newer version of another member, and the page went back to it.
      qc.setQueryData(['shared', key, x.number], x)
      // A shared step shows inside cases, so the open cases must reload too.
      // Its lines count in the compare of the cases with their code.
      for (const k of ['shared', 'case', 'cases', 'case-code', 'case-versions', 'folders']) qc.invalidateQueries({ queryKey: [k, key] })
    },
  })
}

/** The content of one version of a shared step, to compare it with the current one. */
export const useSharedVersion = (key: string, number: number, version: number | null) =>
  useQuery({
    queryKey: ['shared', key, number, 'version', version],
    queryFn: () => api<SharedContent>('GET', `/projects/${key}/shared-steps/${number}/versions/${version}`),
    enabled: version !== null,
  })

/** Move, duplicate, restore and "convert back to steps" for a shared step. */
export function useSharedMore(key: string) {
  const qc = useQueryClient()
  const done = () => {
    for (const k of ['case', 'cases', 'case-versions', 'folders']) qc.invalidateQueries({ queryKey: [k, key] })
    // The request ends when the shared steps are read again, so its spinner stays until the page shows the change.
    return qc.invalidateQueries({ queryKey: ['shared', key] })
  }
  const base = `/projects/${key}/shared-steps`
  return {
    move: useMutation({
      mutationFn: ({ number, folder }: { number: number; folder: number | null }) =>
        api<SharedStep>('PATCH', `${base}/${number}`, folder === null ? { no_folder: true } : { folder_id: folder }),
      onSuccess: done,
    }),
    duplicate: useMutation({ mutationFn: (number: number) => api<SharedStep>('POST', `${base}/${number}/duplicate`), onSuccess: done }),
    restore: useMutation({
      mutationFn: ({ number, version }: { number: number; version: number }) => api<SharedStep>('POST', `${base}/${number}/restore`, { version }),
      onSuccess: done,
    }),
    inline: useMutation({ mutationFn: (number: number) => api<CaseBulkResult>('POST', `${base}/${number}/inline`), onSuccess: done }),
  }
}

// ---- Runs ------------------------------------------------------------------

export const useRunTypes = (key: string) =>
  useQuery({ queryKey: ['run-types', key], queryFn: () => api<RunType[]>('GET', `/projects/${key}/run-types`) })

export function useRunTypeActions(key: string) {
  const qc = useQueryClient()
  const done = () => qc.invalidateQueries({ queryKey: ['run-types', key] })
  return {
    save: useMutation({
      mutationFn: ({ id, ...in_ }: RunTypeInput & { id: number | null }) =>
        id === null
          ? api<RunType>('POST', `/projects/${key}/run-types`, in_)
          : api<RunType>('PUT', `/projects/${key}/run-types/${id}`, in_),
      onSuccess: done,
    }),
    remove: useMutation({
      mutationFn: (id: number) => api<void>('DELETE', `/projects/${key}/run-types/${id}`),
      onSuccess: done,
    }),
  }
}

export const useRuns = (key: string, status: string) =>
  useQuery({
    queryKey: ['runs', key, status],
    queryFn: () => api<RunSummary[]>('GET', `/projects/${key}/runs?status=${status}`),
    // Other testers work in the same runs. Keep the list fresh.
    refetchInterval: 15_000,
    // A new tab keeps the old rows on the screen until the new ones come.
    placeholderData: (prev, q) => (q?.queryKey[1] === key ? prev : undefined),
  })

/** The pass rate of the last closed runs of the same type, up to this run. */
export const useRunTrend = (key: string, number: number, enabled: boolean) =>
  useQuery({ queryKey: ['run-trend', key, number], queryFn: () => api<TrendPoint[]>('GET', `/projects/${key}/runs/${number}/trend`), enabled })

/** A run with a short line for each case. The steps of one case come from useRunItem. */
export const useRun = (key: string, number: number) =>
  useQuery({
    queryKey: ['run', key, number],
    queryFn: () => apiKept<RunList>(`/projects/${key}/runs/${number}/items`),
    refetchInterval: (q) => (q.state.data?.status === 'open' ? 10_000 : false),
  })

const runItemQuery = (key: string, number: number, item: number) => ({
  queryKey: ['run', key, number, 'item', item],
  queryFn: () => api<RunItem>('GET', `/projects/${key}/runs/${number}/items/${item}`),
})

/** One case of a run in full: its steps, and the result of each data row. Other testers work in the same run, so an open run stays fresh. */
export const useRunItem = (key: string, number: number, item: number | undefined, open: boolean) =>
  useQuery({ ...runItemQuery(key, number, item ?? 0), enabled: item !== undefined, refetchInterval: open ? 10_000 : false })

/**
 * Loads the cases that the person probably opens next, so that they show with no wait. In an open run they stay as fresh
 * as the open case: another tester can give them a result.
 */
export function useRunItemsAhead(key: string, number: number, items: (number | undefined)[], open: boolean) {
  useQueries({
    queries: items
      .filter((i) => i !== undefined)
      .map((i) => ({
        ...runItemQuery(key, number, i),
        refetchInterval: open ? 10_000 : (false as const),
        // Nothing on the screen shows them yet: no new drawing of the page for them.
        notifyOnChangeProps: [],
      })),
  })
}

/** Puts the answer of a change of a run on the screen: the numbers of the run, and the case that changed. */
function useRunChanged(key: string, number: number) {
  const qc = useQueryClient()
  return async ({ run, item }: RunChange) => {
    const list = ['run', key, number]
    // A refresh that started before the change can come after it with the old state: drop it.
    await qc.cancelQueries({ queryKey: list, exact: true })
    if (item) {
      const one = runItemQuery(key, number, item.id).queryKey
      await qc.cancelQueries({ queryKey: one, exact: true })
      qc.setQueryData(one, item)
    }
    qc.setQueryData<RunList>(
      list,
      (old) =>
        old && {
          ...old,
          ...run,
          items: item ? old.items.map((i) => (i.id === item.id ? { ...i, status: item.status, assignee: item.assignee, results: item.results } : i)) : old.items,
        },
    )
  }
}

export function useCreateRun(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: RunCreate) => api<RunChange>('POST', `/projects/${key}/runs?answer=short`, in_).then((r) => r.run),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['runs', key] }),
  })
}

/**
 * A save of one result. It names only the fields that the person changed, and the server keeps the others: the copy on
 * the screen can be older than the result of another tester.
 */
export type ResultSave = Partial<ResultUpdate> & { id: number }

/** The actions on one run. Each gives the new numbers of the run and the case that changed, and the screen shows them at once. */
export function useRunActions(key: string, number: number) {
  const qc = useQueryClient()
  const changed = useRunChanged(key, number)
  const done = async (change: RunChange) => {
    await changed(change)
    void qc.invalidateQueries({ queryKey: ['runs', key] })
  }
  // A closed run has the notes and the tests of its report in its list, and an open run does not.
  const turned = async (change: RunChange) => {
    await qc.invalidateQueries({ queryKey: ['run', key, number] })
    await done(change)
  }
  const base = `/projects/${key}/runs/${number}`
  return {
    setResult: useMutation({
      mutationFn: ({ id, ...fields }: ResultSave) => api<RunChange>('PUT', `${base}/results/${id}?answer=short`, fields),
      onSuccess: done,
      // Two saves of one run go one after the other. Each answer holds the full
      // case: with two saves at the same time, the answer of the first save can
      // come last and show the old state (a note that is saved on blur, then a
      // click on a result button).
      scope: { id: `run-results-${key}-${number}` },
    }),
    assign: useMutation({
      mutationFn: ({ item, assignee_id }: { item: number; assignee_id: number | null }) =>
        api<RunChange>('PUT', `${base}/items/${item}/assignee?answer=short`, { assignee_id }),
      onSuccess: done,
    }),
    close: useMutation({ mutationFn: () => api<RunChange>('POST', `${base}/close?answer=short`), onSuccess: turned }),
    reopen: useMutation({ mutationFn: () => api<RunChange>('POST', `${base}/reopen?answer=short`), onSuccess: turned }),
  }
}

// ---- API tokens and Playwright ---------------------------------------------

export const useTokens = () => useQuery({ queryKey: ['tokens'], queryFn: () => api<Token[]>('GET', '/tokens') })

export function useTokenActions() {
  const qc = useQueryClient()
  const done = () => qc.invalidateQueries({ queryKey: ['tokens'] })
  return {
    create: useMutation({ mutationFn: (name: string) => api<Token>('POST', '/tokens', { name }), onSuccess: done }),
    remove: useMutation({ mutationFn: (id: number) => api<void>('DELETE', `/tokens/${id}`), onSuccess: done }),
  }
}

/** The cases that the AI picked for a run type, for what changed in the repository. It asks again every few seconds while the AI works. */
export const useCasePick = (key: string, typeId: number | undefined) =>
  useQuery({
    queryKey: ['case-pick', key, typeId],
    queryFn: () => api<PickState>('GET', `/projects/${key}/run-types/${typeId}/pick`),
    enabled: typeId !== undefined,
    refetchInterval: (q) => (q.state.data?.waiting ? 2000 : false),
  })

/** Asks the AI to pick the cases of a run type again. */
export function useAskCasePick(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (typeId: number) => api<Queued>('POST', `/projects/${key}/run-types/${typeId}/pick`),
    onSuccess: (_, typeId) => qc.invalidateQueries({ queryKey: ['case-pick', key, typeId] }),
  })
}

/** The rating of the manual cases by the AI: which are ready to automate. It asks again every few seconds while the AI works. */
export const useAutomationRating = (key: string) =>
  useQuery({
    queryKey: ['automation-rating', key],
    queryFn: () => api<AutomationRating>('GET', `/projects/${key}/automation/rating`),
    refetchInterval: (q) => (q.state.data?.waiting ? 3000 : false),
  })

/** Asks the AI to rate the manual cases that have no rating. For a lead or an admin. */
export function useRateAutomation(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<Queued>('POST', `/projects/${key}/automation/rating`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['automation-rating', key] }),
  })
}

/** Puts a case in quarantine, or takes it out. For a lead or an admin. */
export function useQuarantine(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ number, on }: { number: number; on: boolean }) => api<Case>('PUT', `/projects/${key}/cases/${number}/quarantine`, { on }),
    onSuccess: (c) => {
      qc.setQueryData(['case', key, c.number], c)
      for (const k of ['cases', 'run', 'runs']) qc.invalidateQueries({ queryKey: [k, key] })
      // The request ends when the Automation page is read again, so its list shows the change when the spinner goes.
      return qc.invalidateQueries({ queryKey: ['automation', key] })
    },
  })
}

export const useAutomation = (key: string) =>
  useQuery({
    queryKey: ['automation', key],
    queryFn: () => api<Automation>('GET', `/projects/${key}/automation`),
    refetchInterval: 15_000,
  })

// ---- AI and GitHub ---------------------------------------------------------

export const useAIStatus = () =>
  useQuery({ queryKey: ['ai-status'], queryFn: () => api<AIStatus>('GET', '/ai/status'), refetchInterval: 20_000 })

export const useAISettings = () =>
  useQuery({ queryKey: ['ai-settings'], queryFn: () => api<AISettings>('GET', '/admin/ai'), refetchInterval: 20_000 })

export function useAIActions() {
  const qc = useQueryClient()
  const done = (s?: AISettings) => {
    if (s) qc.setQueryData(['ai-settings'], s)
    else qc.invalidateQueries({ queryKey: ['ai-settings'] })
    qc.invalidateQueries({ queryKey: ['ai-status'] })
    qc.invalidateQueries({ queryKey: ['activity'] })
  }
  return {
    update: useMutation({ mutationFn: (in_: Partial<AISettingsUpdate>) => api<AISettings>('PATCH', '/admin/ai', in_), onSuccess: done }),
    test: useMutation({ mutationFn: () => api<TestResult>('POST', '/admin/ai/test'), onSuccess: () => done() }),
    retry: useMutation({ mutationFn: (id: number) => api<AISettings>('POST', `/admin/ai/jobs/${id}/retry`), onSuccess: done }),
  }
}

/** The embeddings of Admin › AI. Asks again often while testgem makes embeddings, so the count moves. */
export const useEmbedSettings = () =>
  useQuery({
    queryKey: ['embed-settings'],
    queryFn: () => api<EmbedSettings>('GET', '/admin/embeddings'),
    refetchInterval: (q) => {
      const s = q.state.data
      return s && s.has_key && s.state !== 'paused' && s.embedded + s.refused < s.total ? 3_000 : 20_000
    },
  })

export function useEmbedActions() {
  const qc = useQueryClient()
  const done = (s?: EmbedSettings) => {
    if (s) qc.setQueryData(['embed-settings'], s)
    else qc.invalidateQueries({ queryKey: ['embed-settings'] })
    qc.invalidateQueries({ queryKey: ['ai-status'] })
    qc.invalidateQueries({ queryKey: ['activity'] })
  }
  return {
    update: useMutation({ mutationFn: (in_: Partial<EmbedSettingsUpdate>) => api<EmbedSettings>('PATCH', '/admin/embeddings', in_), onSuccess: done }),
    test: useMutation({ mutationFn: () => api<TestResult>('POST', '/admin/embeddings/test'), onSuccess: () => done() }),
  }
}

export const useGitHubSettings = () =>
  useQuery({ queryKey: ['github-settings'], queryFn: () => api<GitHubSettings>('GET', '/admin/github') })

/** A change of the token changes the access of each project: its banner and its setup list. */
function gitHubChanged(qc: ReturnType<typeof useQueryClient>, s: GitHubSettings) {
  qc.setQueryData(['github-settings'], s)
  qc.invalidateQueries({ queryKey: ['activity'] })
  qc.invalidateQueries({ queryKey: ['project'] })
  qc.invalidateQueries({ queryKey: ['overview'] })
}

export function useUpdateGitHub() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: Partial<GitHubSettingsUpdate>) => api<GitHubSettings>('PATCH', '/admin/github', in_),
    onSuccess: (s) => gitHubChanged(qc, s),
  })
}

/** "Test token": GitHub is asked again about the saved token, and testgem checks each repository. */
export function useTestGitHub() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<GitHubSettings>('POST', '/admin/github/test'),
    onSuccess: (s) => gitHubChanged(qc, s),
  })
}

/** Can testgem read the repository at this address now? For the Repository field, before a save. */
export function useRepoCheck() {
  return useMutation({
    mutationFn: (repo: string) => api<RepoAccess>('GET', `/github/repo-check?${new URLSearchParams({ repo })}`),
  })
}

export const useActivity = () =>
  useQuery({ queryKey: ['activity'], queryFn: () => api<Activity[]>('GET', '/admin/activity') })

export const useInstall = () => useQuery({ queryKey: ['install'], queryFn: () => api<InstallSettings>('GET', '/admin/install') })

export const useAllTokens = () => useQuery({ queryKey: ['all-tokens'], queryFn: () => api<MemberToken[]>('GET', '/admin/tokens') })

/** The settings of the install, the sign-ins of members and the tokens of all members. For an admin. */
export function useInstallActions() {
  const qc = useQueryClient()
  return {
    update: useMutation({
      mutationFn: (in_: Partial<InstallUpdate>) => api<InstallSettings>('PATCH', '/admin/install', in_),
      onSuccess: (data) => {
        qc.setQueryData(['install'], data)
        // The name and the password rule are in the session too.
        qc.invalidateQueries({ queryKey: ['session'] })
      },
    }),
    signOut: useMutation({ mutationFn: (id: number) => api<SignedOut>('POST', `/admin/users/${id}/sign-out`) }),
    removeToken: useMutation({
      mutationFn: (id: number) => api<void>('DELETE', `/admin/tokens/${id}`),
      onSuccess: () => {
        qc.invalidateQueries({ queryKey: ['tokens'] })
        // The delete ends when the list no longer shows the token.
        return qc.invalidateQueries({ queryKey: ['all-tokens'] })
      },
    }),
  }
}

/** The audit log, one page after the other. filter is the query text of the filters. */
export const useAudit = (filter: string) =>
  useInfiniteQuery({
    queryKey: ['audit', filter],
    initialPageParam: 0,
    queryFn: ({ pageParam }) => api<AuditPage>('GET', `/admin/audit?${filter}${pageParam ? `&before=${pageParam}` : ''}`),
    getNextPageParam: (last) => (last.more ? last.entries[last.entries.length - 1].id : undefined),
    // A new filter keeps the old rows on the screen until the new ones come.
    placeholderData: (prev) => prev,
  })

/** The waiting AI proposals for one case, for the AI panel of the case editor. */
export const useCaseProposals = (key: string, number: number) =>
  useQuery({
    queryKey: ['inbox', key, 'case', number],
    queryFn: () => api<Inbox>('GET', `/projects/${key}/inbox?case=${number}`),
    refetchInterval: 20_000,
  })

/** The newest proposals: of one kind, or of all kinds ('all'). */
export const useInbox = (key: string, show: '' | 'done', kind: string) =>
  useQuery({
    queryKey: ['inbox', key, show, kind],
    queryFn: () => api<Inbox>('GET', `/projects/${key}/inbox?show=${show}${kind === 'all' ? '' : `&kind=${kind}`}`),
    refetchInterval: 15_000,
    // A new tab keeps the old cards on the screen until the new ones come.
    placeholderData: (prev, q) => (q?.queryKey[1] === key ? prev : undefined),
  })

/** Accept, reject or undo a proposal. The change can show on any page, so all data loads again. */
export function useDecide(key: string) {
  const qc = useQueryClient()
  return useMutation({
    // edit: the text that a person changed before the accept ("Edit first").
    mutationFn: ({ id, action, edit }: { id: number; action: 'accept' | 'reject' | 'undo'; edit?: SuggestionEdit }) =>
      api<void>('POST', `/projects/${key}/inbox/${id}/${action}`, edit),
    onSettled: () => qc.invalidateQueries(),
  })
}

/** Rejects all waiting proposals of one kind, up to the newest one that the person saw. */
export function useRejectAll(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: Partial<InboxReject>) => api<InboxRejected>('POST', `/projects/${key}/inbox/reject`, in_),
    // The request ends when the screen has the new list, so the dialog closes on an up-to-date inbox.
    onSettled: () => qc.invalidateQueries(),
  })
}

/** Removes the notice of a change that a rule accepted with "Accept and notify". */
export function useMarkSeen(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>('POST', `/projects/${key}/inbox-seen/${id}`),
    // The request ends when the inbox is read again, so the notice goes away when the spinner does.
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: ['inbox', key] }), qc.invalidateQueries({ queryKey: ['project', key] })]),
  })
}

export function useDraftWithAI(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: DraftRequest) => api<Queued>('POST', `/projects/${key}/ai/draft`, in_),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['ai-status'] }),
  })
}

export function useSync(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<SyncReport>('POST', `/projects/${key}/sync`),
    onSuccess: () => qc.invalidateQueries(),
  })
}

export const useCaseIssues = (key: string, number: number) =>
  useQuery({
    queryKey: ['case-issues', key, number],
    queryFn: () => api<CaseIssue[]>('GET', `/projects/${key}/cases/${number}/issues`),
  })

export function useCaseIssueActions(key: string, number: number) {
  const qc = useQueryClient()
  const done = (list: CaseIssue[]) => qc.setQueryData(['case-issues', key, number], list)
  return {
    link: useMutation({
      mutationFn: (issue: string) => api<CaseIssue[]>('POST', `/projects/${key}/cases/${number}/issues`, { issue }),
      onSuccess: done,
    }),
    /** A case can have the same issue number in two repositories, so the repository goes with it. */
    unlink: useMutation({
      mutationFn: (i: Pick<CaseIssue, 'repo' | 'number'>) =>
        api<CaseIssue[]>('DELETE', `/projects/${key}/cases/${number}/issues/${i.number}?repo=${encodeURIComponent(i.repo)}`),
      onSuccess: done,
    }),
  }
}

/** The label and the bug of one failed result of a run. */
export function useFailureActions(key: string, run: number) {
  const done = useRunChanged(key, run)
  const base = `/projects/${key}/runs/${run}/results`
  return {
    label: useMutation({
      mutationFn: ({ id, label }: { id: number; label: string }) => api<RunChange>('PUT', `${base}/${id}/label?answer=short`, { label }),
      onSuccess: done,
    }),
    draftBug: useMutation({ mutationFn: (id: number) => api<BugDraft>('POST', `${base}/${id}/bug-draft`) }),
    fileBug: useMutation({
      mutationFn: ({ id, ...in_ }: BugDraft & { id: number }) => api<RunChange>('POST', `${base}/${id}/bug?answer=short`, in_),
      onSuccess: done,
    }),
  }
}

// ---- Overview, history undo, shared step history ---------------------------

export const useOverview = (key: string) =>
  useQuery({
    queryKey: ['overview', key],
    queryFn: () => api<Overview>('GET', `/projects/${key}/overview`),
    // While the AI writes the weekly summary, ask again every few seconds.
    refetchInterval: (q) => (q.state.data?.week_summary_waiting ? 3000 : 30_000),
  })

/** Asks the AI for a new weekly summary of the project. For a lead or an admin. */
export function useWriteSummary(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<Queued>('POST', `/projects/${key}/summary`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['overview', key] }),
  })
}

export function useUndoVersion(key: string, number: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (version: number) => api<Case>('POST', `/projects/${key}/cases/${number}/versions/${version}/undo`),
    onSuccess: () => qc.invalidateQueries(),
  })
}

export const useSharedVersions = (key: string, number: number) =>
  useQuery({
    queryKey: ['shared', key, number, 'versions'],
    queryFn: () => api<SharedVersion[]>('GET', `/projects/${key}/shared-steps/${number}/versions`),
  })

// ---- Attachments -----------------------------------------------------------

export function useAttachmentActions(key: string, run: number) {
  const qc = useQueryClient()
  const done = () => qc.invalidateQueries({ queryKey: ['run', key, run] })
  return {
    upload: useMutation({
      /** step: a screenshot of one step (from 1), or none for a file of the whole result. */
      mutationFn: async ({ result, file, step }: { result: number; file: File; step?: number }) => {
        const form = new FormData()
        form.append('file', file)
        const at = step ? `?step=${step}` : ''
        const res = await fetch(`/api/projects/${key}/runs/${run}/results/${result}/attachments${at}`, { method: 'POST', body: form })
        const data = await res.json().catch(() => ({}))
        if (!res.ok) throw new ApiError(res.status, data.error ?? 'The file was not saved.')
        return data as Attachment
      },
      onSuccess: done,
    }),
    // The key lets a screenshot find its own remove among the requests that wait (useRemoving in StepImages).
    remove: useMutation({ mutationKey: ['attachment-remove'], mutationFn: (id: string) => api<void>('DELETE', `/attachments/${id}`), onSuccess: done }),
  }
}

// ---- Step screenshots -------------------------------------------------------

/** Uploads a screenshot for a step of a case or a shared step. It is a part of the case only after a save. */
export const useStepImageUpload = (key: string) =>
  useMutation({
    mutationKey: ['step-image'],
    mutationFn: async (file: File) => {
      const form = new FormData()
      form.append('file', file)
      const res = await fetch(`/api/projects/${key}/step-images`, { method: 'POST', body: form })
      const data = await res.json().catch(() => ({}))
      if (!res.ok) throw new ApiError(res.status, data.error ?? 'The screenshot was not saved.')
      return data as StepImage
    },
  })

/** True while a step screenshot uploads: a save waits for it. */
export const useStepImageUploading = () => useIsMutating({ mutationKey: ['step-image'] }) > 0

// ---- Profile, smart views, issue of a failure ------------------------------

/** Sets or removes the photo of the member who is signed in. */
export function usePhotoActions() {
  const qc = useQueryClient()
  // The change counts as done when the session shows the new photo.
  const done = () => {
    qc.invalidateQueries({ queryKey: ['users'] })
    return qc.invalidateQueries({ queryKey: ['session'] })
  }
  return {
    upload: useMutation({
      mutationFn: async (file: File) => {
        const form = new FormData()
        form.append('file', file)
        const res = await fetch('/api/me/photo', { method: 'PUT', body: form })
        const data = await res.json().catch(() => ({}))
        if (!res.ok) throw new ApiError(res.status, data.error ?? (res.status === 413 ? 'This picture is too large. The limit is 1 MB.' : 'The photo was not saved.'))
        return data as User
      },
      onSuccess: done,
    }),
    remove: useMutation({ mutationFn: () => api<User>('DELETE', '/me/photo'), onSuccess: done }),
  }
}

export function useUpdateProfile() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (in_: Partial<ProfileUpdate>) => api<ProfileSaved>('PATCH', '/me', in_),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['users'] })
      // A new password removes the API tokens of the member.
      qc.invalidateQueries({ queryKey: ['tokens'] })
      qc.invalidateQueries({ queryKey: ['all-tokens'] })
      // The save counts as done when the session shows it, so a choice never jumps back to the old value.
      return qc.invalidateQueries({ queryKey: ['session'] })
    },
  })
}

export function useResultIssue(key: string, run: number) {
  const done = useRunChanged(key, run)
  return useMutation({
    mutationFn: ({ id, issue }: { id: number; issue: string }) => api<RunChange>('PUT', `/projects/${key}/runs/${run}/results/${id}/issue?answer=short`, { issue }),
    onSuccess: done,
  })
}

// ---- Row history, case copy, shared step delete, groups ---------------------

export const useRowHistory = (key: string, run: number, result: number) =>
  useQuery({
    queryKey: ['run', key, run, 'history', result],
    queryFn: () => api<RowHistory[]>('GET', `/projects/${key}/runs/${run}/results/${result}/history`),
  })

export function useDuplicateCase(key: string, number: number) {
  const changed = useCaseChanged(key)
  return useMutation({ mutationFn: () => api<Case>('POST', `/projects/${key}/cases/${number}/duplicate`), onSuccess: changed })
}

export function useDeleteShared(key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (number: number) => api<void>('DELETE', `/projects/${key}/shared-steps/${number}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['shared', key] }),
  })
}

export function useGroupActions() {
  const qc = useQueryClient()
  // The change counts as done when the lists show it.
  const done = () => Promise.all([qc.invalidateQueries({ queryKey: ['groups'] }), qc.invalidateQueries({ queryKey: ['projects'] })])
  return {
    rename: useMutation({ mutationFn: ({ id, ...in_ }: GroupInput & { id: number }) => api<Group>('PATCH', `/groups/${id}`, in_), onSuccess: done }),
    remove: useMutation({ mutationFn: (id: number) => api<void>('DELETE', `/groups/${id}`), onSuccess: done }),
  }
}

/**
 * The definitions that a text can mention with [[name]]. With all: each one of the project and of its folders, the
 * ones of the project first. With no folder and no case: the ones of the project. With
 * folder: the ones of that folder and the folders above it (the nearest first), then the project. With case: the own
 * ones of the case first. The first one of a name is the one that a mention finds.
 */
export const useDefinitions = (key: string, from: { folder?: number | null; case?: number; all?: boolean } = {}, enabled = true) => {
  const q = from.all ? '?all=true' : from.case ? `?case=${from.case}` : from.folder ? `?folder=${from.folder}` : ''
  return useQuery({
    queryKey: ['definitions', key, from.all ? 'all' : from.case ? `case-${from.case}` : from.folder ? `folder-${from.folder}` : 'project'],
    queryFn: () => api<DefinitionEntry[]>('GET', `/projects/${key}/definitions${q}`),
    enabled,
  })
}

export const useDefinition = (key: string, id: number) =>
  useQuery({
    queryKey: ['definition', key, id],
    queryFn: () => api<DefinitionDetail>('GET', `/projects/${key}/definitions/${id}`),
    enabled: id > 0,
  })

/**
 * Make, change and delete a definition of the project or of a folder. A rename writes the new name in each text that
 * mentions it: the cases, the shared steps, the folders and the data sets load again.
 */
export function useDefinitionActions(key: string) {
  const qc = useQueryClient()
  const done = (d?: DefinitionDetail) => {
    if (d) qc.setQueryData(['definition', key, d.id], d)
    for (const k of ['definitions', 'definition', 'case', 'cases', 'case-versions', 'shared', 'folders', 'data-sets'])
      qc.invalidateQueries({ queryKey: [k, key] })
  }
  return {
    create: useMutation({
      mutationFn: (in_: DefinitionInput) => api<DefinitionDetail>('POST', `/projects/${key}/definitions`, in_),
      onSuccess: done,
    }),
    save: useMutation({
      mutationFn: ({ id, ...in_ }: DefinitionInput & { id: number }) => api<DefinitionDetail>('PUT', `/projects/${key}/definitions/${id}`, in_),
      onSuccess: done,
    }),
    remove: useMutation({
      mutationFn: (id: number) => api<void>('DELETE', `/projects/${key}/definitions/${id}`),
      onSuccess: () => done(),
    }),
  }
}
