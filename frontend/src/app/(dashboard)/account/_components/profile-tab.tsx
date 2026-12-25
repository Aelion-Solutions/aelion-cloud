import { useRef } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PanelShell, PanelToolbar, PanelBody, PanelFooter } from '@/components/shell'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Check, Camera, X, Upload } from 'lucide-react'
import { AppLoader } from '@/components/app-loader'
import { getAssetUrl } from '@/lib/utils'

interface User {
  id: string
  username: string
  email: string
  role: string
  avatarUrl?: string | null
}

export interface ProfileTabProps {
  user: User | null
  profile: { username: string; email: string }
  setProfile: (profile: { username: string; email: string }) => void
  profileLoading: boolean
  avatarUploading: boolean
  onProfileSave: () => Promise<void>
  onAvatarUpload: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>
  onAvatarDelete: () => Promise<void>
}

export function ProfileTab({
  user,
  profile,
  setProfile,
  profileLoading,
  avatarUploading,
  onProfileSave,
  onAvatarUpload,
  onAvatarDelete,
}: ProfileTabProps) {
  const avatarInputRef = useRef<HTMLInputElement>(null)

  return (
    <PanelShell>
      <PanelToolbar>
        <div>
          <p className="text-sm font-medium">Profile Information</p>
          <p className="text-xs text-muted-foreground">Update your account details</p>
        </div>
      </PanelToolbar>
      <PanelBody className="space-y-4">
        {/* Avatar Section */}
        <div className="flex items-start gap-4">
          <div className="relative group">
            <Avatar className="h-16 w-16 border border-border/70">
              {user?.avatarUrl && (
                <AvatarImage 
                  src={getAssetUrl(user.avatarUrl)} 
                  alt={user?.username || 'Avatar'} 
                />
              )}
              <AvatarFallback className="bg-primary/10 text-lg text-primary">
                {user?.username?.[0]?.toUpperCase() || 'U'}
              </AvatarFallback>
            </Avatar>
            
            {/* Upload overlay */}
            <button
              type="button"
              aria-label="Upload avatar"
              className="absolute inset-0 flex cursor-pointer items-center justify-center rounded-full bg-black/60 opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
              onClick={() => avatarInputRef.current?.click()}
              disabled={avatarUploading}
            >
              {avatarUploading ? (
                <AppLoader size="sm" className="text-white" />
              ) : (
                <Camera className="h-4 w-4 text-white" />
              )}
            </button>
            
            {/* Hidden file input */}
            <input
              ref={avatarInputRef}
              type="file"
              accept="image/jpeg,image/png,image/gif,image/webp"
              className="hidden"
              onChange={onAvatarUpload}
              disabled={avatarUploading}
            />
          </div>
          
          <div className="flex-1 space-y-2">
            <div>
              <h3 className="text-sm font-semibold">{user?.username}</h3>
              <Badge variant="secondary" className="capitalize">{user?.role}</Badge>
            </div>
            
            <div className="flex gap-2 pt-2">
              <Button
                variant="outline"
                size="sm"
                onClick={() => avatarInputRef.current?.click()}
                disabled={avatarUploading}
              >
                {avatarUploading ? (
                  <AppLoader size="sm" className="mr-1" />
                ) : (
                  <Upload className="h-4 w-4 mr-1" />
                )}
                Upload Photo
              </Button>
              {user?.avatarUrl && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={onAvatarDelete}
                  disabled={avatarUploading}
                  className="text-destructive hover:text-destructive"
                >
                  <X className="h-4 w-4 mr-1" />
                  Remove
                </Button>
              )}
            </div>
            <p className="text-xs text-muted-foreground">
              JPEG, PNG, GIF or WebP. Max 2MB.
            </p>
          </div>
        </div>

        <div className="grid gap-4">
          <div className="space-y-2">
            <Label htmlFor="username">Username</Label>
            <Input
              id="username"
              value={profile.username}
              disabled
              className="bg-muted"
            />
            <p className="text-xs text-muted-foreground">Username cannot be changed</p>
          </div>

          <div className="space-y-2">
            <Label htmlFor="email">Email</Label>
            <Input
              id="email"
              type="email"
              value={profile.email}
              onChange={(e) => setProfile({ ...profile, email: e.target.value })}
              placeholder="your@email.com"
            />
          </div>
        </div>

      </PanelBody>
      <PanelFooter>
        <Button onClick={onProfileSave} disabled={profileLoading}>
          {profileLoading ? (
            <>
              <AppLoader size="sm" className="mr-2" />
              Saving...
            </>
          ) : (
            <>
              <Check className="mr-2 h-4 w-4" />
              Save Changes
            </>
          )}
        </Button>
      </PanelFooter>
    </PanelShell>
  )
}
