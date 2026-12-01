export interface Author {
  id: number
  username: string
  avatar_url: string
}

export interface UserProfile extends Author {
  bio: string
}

export interface FeedNote {
  id: number
  title: string
  cover_url: string
  created_at: string
  author: Author
}

export interface FeedResponse {
  note_list: FeedNote[]
  next_time: number
  has_more: boolean
}

export interface NoteDetail extends FeedNote {
  description: string
  images: { id: number; url: string }[]
  tags: string[]
}

export interface CommentItem {
  id: number
  author_id: number
  content: string
  created_at: string
}

export interface Notice {
  id: number
  type: 'like' | 'comment'
  comment_id?: number
  note_id: number
  sender_id: number
  created_at: string
}
